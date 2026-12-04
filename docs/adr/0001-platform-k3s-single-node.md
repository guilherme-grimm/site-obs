# 0001 — Platform: single-node k3s with a hard RAM budget

**Status:** Accepted

## Context

The VPS (`grimm0`, Hostinger KVM 4: 4 vCPU, 15Gi RAM, 194G disk) is shared with
Coolify + its traefik, Foundry, Umami, 4× Teamspeak and a Minecraft server that
spikes to ~7Gi. Snapshot 2026-11-30: ~5.7Gi available. The project gets
**~2.5Gi total**, everything included.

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
  - kubelet `system-reserved` / `kube-reserved` + eviction thresholds so the
    node evicts our pods before the kernel OOM killer picks a random victim.
- Keep the bundled **metrics-server** (HPA on CPU) and **local-path
  provisioner** (PVCs for NATS, VictoriaMetrics, VictoriaTraces, OpenBao).
- **Every pod gets requests and limits.** The sum of limits is the budget. This
  is the only way to make "≤2.5Gi" a guarantee rather than a hope.
- **PriorityClasses**, highest to lowest: platform (Flux, OpenBao, ESO,
  cloudflared) → telemetry → app (edge, consumer, NATS) → load (k6). Under
  pressure the load generator dies first, the receipts survive.
- Before install: verify k3s pod/service CIDRs (`10.42.0.0/16`, `10.43.0.0/16`)
  don't collide with Coolify's Docker networks; override if they do.

### RAM budget (estimates, to be replaced with measurements)

| Component | Steady | Notes |
|---|---|---|
| k3s server + kubelet + containerd | ~500Mi | not bounded by pod limits |
| Flux (source, kustomize, helm, notification) | ~200Mi | no image-automation controllers |
| OpenBao | ~120Mi | |
| External Secrets Operator | ~60Mi | controller only |
| cloudflared | ~40Mi | |
| NATS JetStream | ~60Mi | file storage, small memory store |
| edge ×3, consumer ×2 | ~150Mi | Go, ~30Mi each |
| VictoriaMetrics single + vmagent | ~210Mi | |
| node_exporter + cAdvisor + kube-state-metrics | ~190Mi | |
| VictoriaTraces | ~150Mi | |
| Grafana | ~150Mi | |
| Pyroscope | ~300Mi | first to shed |
| **Steady total** | **~2.13Gi** | |
| k6 during a run | +~250Mi | **~2.38Gi peak** |

Shedding order when the box is tight: Pyroscope off → lower trace sampling →
cap HPA max replicas.

## Consequences

- The "kill a pod" demo shows **restart + backlog behaviour on one node**: the
  Deployment controller recreates the pod, JetStream holds and redelivers. It
  does not show rescheduling to another node. All public writeups say so.
- k3s itself sits outside pod limits; if it grows, the budget shrinks. Revisit
  with a systemd `MemoryMax` drop-in only if measured usage demands it.
- Kubernetes priorities don't protect us from the MC server: the kernel OOM
  killer doesn't know about PriorityClasses. Limits keep *us* from being the
  cause; kubelet eviction keeps us from being collateral at random.

## Rejected alternatives

- **Full Kubernetes (kubeadm)**: more RAM for no story gain on one node.
- **Docker Compose / Coolify-native**: no pod lifecycle, no HPA, which is half
  the demo.
- **k3s bundled traefik / servicelb**: fights Coolify for 80/443.
