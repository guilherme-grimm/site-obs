# 0005 — Telemetry: VictoriaMetrics + VictoriaTraces (+ Pyroscope, conditional)

**Status:** Accepted

## Context

The telemetry is the product: per-service RED metrics, SLO burn, whole-VPS
resource usage, traces across the bus, and CPU flame graphs under load. All
inside the RAM budget (ADR 0001).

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
  would be missing. The standalone one follows upstream's quick start:
  `/` (ro), `/var/run`, `/sys` (ro), `/var/lib/docker` (ro), `/dev/disk`
  (ro), **`privileged`**, and `/dev/kmsg`.
  **Security note: this is a privileged pod with the Docker socket.**
  `/var/run` includes `docker.sock`, and access to that socket is root on the
  host; a read-only mount doesn't prevent API calls over it. `privileged`
  removes the remaining isolation. Mitigations: no `hostNetwork`, so the
  NetworkPolicy applies; ingress from vmagent to the scrape port only; a
  pinned image digest. Accepted as the price of the whole-VPS dashboard.
  Dropping Docker-tenant visibility removes the socket mount, and dropping
  disk/kmsg metrics removes `privileged`.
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
- Retention: **7d**. First component to shed under memory pressure.

## Consequences

- Three storage backends, all single-node on local-path PVCs. Losing the node
  loses history. Acceptable for a demo; backups are a later chunk.
- Logs are not in v1. `kubectl logs` over Tailscale covers debugging;
  VictoriaLogs is the obvious addition later if needed.

## Rejected alternatives

- **Prometheus**: same query language, several times the RAM.
- **Grafana Tempo / Jaeger (Badger)**: heavier than VictoriaTraces; Tempo wants
  object storage to be comfortable.
- **Parca**: kept as the fallback if Pyroscope doesn't fit.
- **Grafana Alloy as the single agent**: one more heavyweight process doing
  what vmagent + direct OTLP + SDK push already do.
