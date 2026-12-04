# 0001 — Platform: single-node k3s with a hard RAM budget

**Status:** Accepted

## Context

The VPS (`grimm0`, Hostinger KVM 4: 4 vCPU, 15Gi RAM, 194G disk) is shared with
Coolify + its traefik, Foundry, Umami, 4× Teamspeak and a Minecraft server that
spikes to ~7Gi. Snapshot 2026-11-30: ~5.7Gi available.

The story is pod lifecycle, backlog absorption and autoscaling, not multi-node
scheduling.

## Decision

- **k3s, single node**, installed by a hand-run script kept in `scripts/`.
- Install flags (finalized in the host-bootstrap chunk):
  - `--disable=traefik` and `--disable=servicelb`: Coolify's traefik owns
    80/443; nothing in the cluster binds host ports (ingress is the tunnel, see
    ADR 0004).
  - `--secrets-encryption`: Kubernetes Secrets encrypted at rest (ADR 0006
    relies on it).
  - kubelet `system-reserved` / `kube-reserved` + eviction thresholds. This is
    a **mitigation**: if another tenant's memory grows faster than the kubelet
    observes it, the kernel OOM killer acts before eviction does.
- Keep the bundled **metrics-server** (HPA on CPU) and **local-path
  provisioner** (PVCs for NATS, VictoriaMetrics, VictoriaTraces, OpenBao).

### The budget rule

The budget covers **everything this project runs, k3s included**:

> k3s allowance + Σ pod memory **limits**, computed at **HPA max replicas** and
> **during a k6 run** ≤ the cap.

- Limits, not estimates: a limit is the most a pod can hold before the cgroup
  OOM-kills it, so the sum of limits is the only number that can be enforced.
- **No rollout surge:** single-replica workloads with RWO PVCs use `Recreate`;
  scaled Deployments use `maxSurge: 0, maxUnavailable: 1`. Surge never adds to
  the sum.
- HPA max replicas are part of the budget, not a tuning knob: edge max 4,
  consumer max 3.
- k3s (server + kubelet + containerd) sits outside pod limits; it gets a fixed
  ~500Mi allowance, revisited after measurement.

### Eviction order: memory requests == limits

The kubelet ranks pods for eviction by (1) whether usage exceeds requests,
(2) priority, (3) usage relative to requests. Priority alone doesn't decide.

- Every container sets **memory requests == memory limits**. A container can't
  use more than its limit, so it never exceeds its request, so under node
  pressure the kubelet ranks purely by **PriorityClass**.
- PriorityClasses, highest to lowest: platform (Flux, OpenBao, ESO, cloudflared,
  public proxy) → telemetry → app (edge, consumer, NATS) → load (k6). With the
  rule above, k6 is evicted first, the receipts last.
- CPU requests stay below CPU limits, so pods are **Burstable, not Guaranteed**,
  on purpose: Burstable `oom_score_adj` = `1000 − 1000 × memRequest /
  nodeMemory`, ~975–997 for our pod sizes (48–384Mi) on a 15Gi node. **If the host hits a
  kernel OOM, our pods die before the box's other tenants.** This project is the
  guest on this box.
- Before install: verify k3s pod/service CIDRs (`10.42.0.0/16`, `10.43.0.0/16`)
  don't collide with Coolify's Docker networks; override if they do.

### Budget (estimated steady usage → planned limit)

| Component | Steady | Limit | Notes |
|---|---|---|---|
| k3s server + kubelet + containerd | ~500Mi | 500Mi | allowance, not a cgroup limit |
| Flux (source, kustomize, helm, notification) | ~210Mi | 320Mi | no image-automation controllers |
| OpenBao | ~120Mi | 160Mi | |
| External Secrets Operator | ~60Mi | 96Mi | controller only |
| cloudflared + public auth-stripping proxy | ~60Mi | 96Mi | ADR 0004 |
| NATS JetStream + exporter sidecar | ~80Mi | 128Mi | |
| edge (max 4) + consumer (max 3) | ~210Mi | 336Mi | 48Mi each, at HPA max |
| VictoriaMetrics single + vmagent | ~210Mi | 352Mi | |
| node_exporter + cAdvisor + kube-state-metrics | ~190Mi | 256Mi | |
| VictoriaTraces | ~150Mi | 192Mi | |
| Grafana | ~150Mi | 192Mi | |
| Pyroscope | ~300Mi | 384Mi | first to shed |
| **Total, no load run** | **2240Mi (~2.19Gi)** | **3012Mi (~2.94Gi)** | |
| k6 during a run | ~250Mi | 300Mi | |
| **Total, during a run** | **2490Mi (~2.43Gi)** | **3312Mi (~3.23Gi)** | |

Units: Mi and Gi are binary (1Gi = 1024Mi), matching Kubernetes quantities.

### Cap: 3.25Gi, k3s included

The original 2.5Gi cap was set against steady estimates, which the rule above
rejects. With honest limits the stack needs ~2.94Gi at rest and ~3.23Gi during
a nightly run. The cap is **3.25Gi (3328Mi)**, with 16Mi of headroom at the run
peak. k6's limit is 300Mi to fit (it's the lowest priority and runs at night).
If a host re-snapshot before the bootstrap chunk shows less headroom (MC peak
vs. free memory), Pyroscope moves to v2 first (−384Mi → 2928Mi, ~2.86Gi peak).

Shedding order at runtime: Pyroscope off → lower trace sampling → lower HPA max
replicas.

## Consequences

- The "kill a pod" demo shows **restart + backlog behaviour on one node**: the
  Deployment controller recreates the pod, JetStream holds and redelivers. It
  does not show rescheduling to another node. All public writeups say so.
- Limits are estimates until measured. The first deployed chunks replace the
  Steady column with real numbers, and limits get re-derived from them.
- Requests == limits means the scheduler reserves the full limit. On one node
  with no other k8s tenants that costs nothing.
- `maxSurge: 0` makes rollouts briefly drop one replica. Fine for a demo, and
  visible on the dashboards.

## Rejected alternatives

- **Full Kubernetes (kubeadm)**: more RAM for no story gain on one node.
- **Docker Compose / Coolify-native**: no pod lifecycle, no HPA, which is half
  the demo.
- **k3s bundled traefik / servicelb**: fights Coolify for 80/443.
- **Guaranteed QoS (CPU requests == limits too)**: `oom_score_adj` −997 would
  make the kernel kill the box's other tenants (MC) before us, and CPU limits
  would throttle the workload under load.
