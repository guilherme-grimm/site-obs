# 0005 — Telemetry: VictoriaMetrics + VictoriaTraces (+ Pyroscope, conditional)

**Status:** Accepted

## Context

The telemetry is the product: per-service RED metrics, SLO burn, whole-VPS
resource usage, and traces across the bus, plus CPU flame graphs under load
if the budget allows them (ADR 0001). All inside the RAM budget.

## Decision

### Metrics

- **VictoriaMetrics single-node** + **vmagent** for scraping. MetricsQL is a
  PromQL superset; Grafana dashboards are portable.
- Scrape targets: edge, consumer, NATS, Flux controllers, **node_exporter**
  (host), **cAdvisor** (all containers on the box, including Coolify/Docker
  tenants and the MC server: the "whole VPS" dashboard), **kube-state-metrics**
  (pod restarts, replica counts, HPA state: needed for the kill-a-pod and
  autoscaling stories).
- **cAdvisor is a standalone DaemonSet, not the kubelet's built-in one.** The
  kubelet's embedded cAdvisor only sees k3s's containerd, so Docker tenants
  would be missing. It follows upstream's **Kubernetes** DaemonSet
  (`deploy/kubernetes/base/daemonset.yaml`), not the Docker quick start: all
  read-only mounts of `/` (as `/rootfs`), `/var/run`, `/sys`,
  `/var/lib/docker` and `/dev/disk`; **not privileged**; no `/dev/kmsg`;
  `automountServiceAccountToken: false`.
  - **Memory:** upstream's manifest requests 400Mi (limit 2000Mi), sized for
    big nodes. We plan a **160Mi** limit with `--docker_only`, a 30s
    `--housekeeping_interval` and unused metric families turned off
    (`--disable_metrics`), and measure it when it's deployed (roadmap chunk 10).
    The measurement window is at least 7 days and must include a nightly k6
    run and the Minecraft server's busy hours, so tenant churn and our own
    peak are both in it. "Doesn't fit" means any OOM kill or restart in that
    window, or a peak working set above 90% of the limit; an OOM-killed
    container never shows usage above its limit, so usage alone can't prove
    a fit. If it doesn't fit, it gets shed: the whole-VPS dashboard falls back to node_exporter (host
    totals, no per-tenant split).
  - **Split of duties:** `--docker_only` makes the standalone cAdvisor report
    Docker containers (the other tenants) plus the root cgroup only. k3s pods
    come from the kubelet's built-in cAdvisor endpoint (`/metrics/cadvisor`),
    which vmagent scrapes as well.
  - **Security note: this pod can reach the Docker socket.** The `/var/run`
    mount contains `docker.sock`, and access to that socket is root on the
    host; a read-only mount doesn't prevent API calls over it. Dropping
    Docker-tenant visibility means removing the `/var/run` mount itself, not
    some separate socket mount.
  - **Network:** no `hostNetwork`. A NetworkPolicy allows ingress to the
    scrape port from vmagent only, except that Kubernetes NetworkPolicy
    **always allows traffic from the pod's own node**. Any host process,
    privileged or not, can reach the scrape port and read every tenant's
    per-container metrics, including whatever the tenants put in container
    labels. This is not isolation from unprivileged host users. Accepted only
    while every account on the host is trusted; adding an untrusted one
    reopens this decision.
  - Pinned image digest. Accepted as the price of the whole-VPS dashboard.
- Retention: **30d**.
- Go services expose Prometheus-format `/metrics` via `client_golang`.

### Traces

- **VictoriaTraces** single-node, OTLP ingest, queried by Grafana through its
  **Jaeger datasource** (`/select/jaeger`). The Tempo-compatible API is
  experimental; not relied on.
- **No OTel Collector in v1.** Go services export OTLP directly to
  VictoriaTraces. A collector comes back only if we need tail sampling or
  fan-out.
- Head sampling, parent-based ratio, configurable by env. Default decided in
  the edge chunk.
- Retention: **7d**.
- **Pinned version, read the changelog before upgrading.** VictoriaTraces is
  pre-1.0 (v0.13.0, 2026-11-05) and recent releases changed ingest endpoints.

### Metric → trace navigation

VictoriaMetrics **does not store exemplars** (declined upstream in 2024), so
"click the p99 dot, land on the trace" isn't available. Instead, Grafana
**correlations / data links** open a Jaeger query scoped to the panel's time
range, service and operation, with `minDuration` set to the latency being
investigated. Fewer clicks lost than it sounds, and it's honest about the stack.

### Profiles (conditional)

- **Not in v1 by default.** Pyroscope ships only if the bootstrap re-snapshot
  allows the 3.6Gi budget (ADR 0001, roadmap chunk 16). When it does:
- **Pyroscope** single-binary, Go services **push** via the Pyroscope Go SDK
  (no scraping agent). CPU + alloc profiles.
- Retention: **7d**. First component to shed under memory pressure, if it's
  running.

## Consequences

- Two storage backends by default (three with Pyroscope), all single-node on
  local-path PVCs. Losing the node
  loses history. Acceptable for a demo; backups are a later chunk.
- Logs are not in v1. `kubectl logs` over Tailscale covers debugging;
  VictoriaLogs is the obvious addition later if needed.

## Rejected alternatives

- **Prometheus**: same query language, several times the RAM.
- **Grafana Tempo / Jaeger (Badger)**: heavier than VictoriaTraces; Tempo wants
  object storage to be comfortable.
- **Parca**: the lighter alternative if profiling is ever wanted below
  Pyroscope's 384Mi.
- **Grafana Alloy as the single agent**: one more heavyweight process doing
  what vmagent + direct OTLP + SDK push already do.
