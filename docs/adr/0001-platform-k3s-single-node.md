# 0001 — Platform: single-node k3s with a designed RAM budget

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
  - **Not** `--disable-network-policy`: k3s's embedded network-policy
    controller (kube-router) is on by default, and ADRs 0005 and 0006 rely on
    NetworkPolicy being enforced.
  - kubelet `system-reserved` / `kube-reserved` + eviction thresholds. This is
    a **mitigation**: if another tenant's memory grows faster than the kubelet
    observes it, the kernel OOM killer acts before eviction does.
- Keep the bundled **metrics-server** (HPA on CPU) and **local-path
  provisioner** (PVCs for NATS, VictoriaMetrics, VictoriaTraces, OpenBao).

### The budget rule

The budget covers **everything this project runs**, in two parts:

> **enforced**: Σ memory **limits** of our pods at **HPA max replicas**, **during
> a k6 run**, plus **rollout overlap**
> **+ unenforced allowance**: k3s processes and the k3s-packaged system pods
> **≤ the cap.**

- Limits, not estimates: a limit is the most a pod can hold before the cgroup
  OOM-kills it, so each pod's limit is a real bound. The enforced *sum* holds
  except during rollout and HPA overlap, which is bounded in time (below), not
  in bytes.
- **The allowance as a whole is not enforced.** Only CoreDNS has a limit.
  k3s (server + kubelet +
  containerd, ~500Mi) runs outside pod limits. The packaged system pods use
  k3s's own manifests: CoreDNS (limit 170Mi), metrics-server (request 70Mi,
  **no limit**), local-path-provisioner (no resources set). They're counted
  at those values or estimates and measured in the host-bootstrap chunk (6). The cap is a
  budget we design to, not a hard limit the kernel enforces.
- **Rollouts, by workload kind:**
  - **Single-replica Deployments** (Flux controllers, ESO, cloudflared, the
    proxy, vmagent, Grafana, kube-state-metrics) use `Recreate`,
    which waits for the old pod to terminate before creating the new one.
    They're patched with Kustomize where a chart doesn't expose `strategy`.
  - **StatefulSets** (OpenBao, NATS, VictoriaMetrics single, VictoriaTraces,
    and Pyroscope in single-binary mode, if it ships: the charts' defaults)
    keep the default `RollingUpdate`. A StatefulSet
    replaces a pod only after the old one with the same identity is gone, so a
    single replica never overlaps. (StatefulSet `Recreate` exists only as an
    alpha strategy since Kubernetes v1.37, disabled by default behind the
    `StatefulSetRecreateStrategy` feature gate; it isn't needed here.)
  - **Scaled Deployments** (edge, consumer) use `maxSurge: 0,
    maxUnavailable: 1` and `terminationGracePeriodSeconds: 10`.
  - **DaemonSets** (node_exporter, cAdvisor) and **k3s system pods** keep their
    default rolling strategy. Under GitOps, a change rolls out when it's
    merged and reconciled, so changes to them are merged outside the k6
    window. k3s upgrades are run by hand, also outside it.
- **Overlap is bounded in time, not in bytes.** Kubernetes doesn't count
  terminating pods toward replicas, so a rollout or an HPA scale-down/up can
  briefly run several terminating pods next to their replacements. The budget
  carries one pod per scaled Deployment (96Mi). Anything beyond that is a
  spike, bounded only in time: the 10s grace period, after which the kubelet
  sends SIGKILL. Nothing enforces our sum during it. Kubelet eviction watches
  node-wide `memory.available` and protects the host, not this budget.
- HPA max replicas are part of the budget, not a tuning knob: edge max 4,
  consumer max 3.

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
  kernel OOM, our pods are the likely first victims**, ahead of tenants at the
  Docker default of 0. That's a mitigation, not a guarantee: once our pods are
  gone and pressure continues, the kernel kills another tenant. This project is
  the guest on this box.
- Before install: verify k3s pod/service CIDRs (`10.42.0.0/16`, `10.43.0.0/16`)
  don't collide with Coolify's Docker networks; override if they do.

### Budget (estimated steady usage → planned limit)

**Enforced: our pods**

| Component | Steady | Limit | Notes |
|---|---|---|---|
| Flux (source, kustomize, helm, notification) | ~210Mi | 320Mi | no image-automation controllers |
| OpenBao | ~120Mi | 160Mi | |
| External Secrets Operator | ~60Mi | 96Mi | controller only |
| cloudflared + public auth-stripping proxy | ~60Mi | 96Mi | ADR 0004 |
| NATS JetStream + exporter sidecar | ~80Mi | 128Mi | |
| edge (max 4) + consumer (max 3) | ~210Mi | 336Mi | 48Mi each, at HPA max |
| VictoriaMetrics single + vmagent | ~210Mi | 352Mi | |
| node_exporter | ~20Mi | 32Mi | DaemonSet |
| cAdvisor | ~120Mi | 160Mi | DaemonSet; upstream requests 400Mi, trimmed flags, measured when deployed in chunk 10 (ADR 0005) |
| kube-state-metrics | ~50Mi | 64Mi | |
| VictoriaTraces | ~150Mi | 192Mi | |
| Grafana | ~150Mi | 192Mi | |
| rollout overlap (1 terminating edge + 1 consumer) | — | 96Mi | scaled Deployments only |
| k6 during a run | ~250Mi | 300Mi | |
| **Enforced, during a run** | | **2524Mi** | |

**Conditional add-on** (not in v1 by default, see the cap below): Pyroscope,
~300Mi steady, **384Mi** limit.

**Unenforced allowance**

| Component | Budgeted | Basis |
|---|---|---|
| k3s server + kubelet + containerd | 500Mi | estimate, measured in chunk 6 |
| CoreDNS | 170Mi | k3s manifest limit |
| metrics-server | 70Mi | k3s manifest request; no limit |
| local-path-provisioner | 30Mi | estimate; no resources in manifest |
| **Allowance** | **770Mi** | |

**Run peak (default, no Pyroscope): 2524 + 770 = 3294Mi (~3.22Gi).** At rest
(no k6): 2994Mi. With Pyroscope: 3678Mi (~3.59Gi) at the run peak, 3378Mi at
rest.

Units: Mi and Gi are binary (1Gi = 1024Mi), matching Kubernetes quantities.

### Cap: 3.25Gi → Pyroscope is conditional

Counting the system pods and rollout overlap, the full stack doesn't fit
3.25Gi (3328Mi), not even at rest. Decision:

- **Default: cap stays 3.25Gi and Pyroscope moves out of v1.** Run peak
  3294Mi, 34Mi of headroom.
- **Pyroscope comes back (roadmap chunk 16)** only if the host re-snapshot at
  bootstrap shows the box can give this project **3.6Gi (3686Mi)** with the MC
  server at its observed peak. In that case the cap becomes 3.6Gi and the run
  peak is 3678Mi (8Mi of headroom).

The re-snapshot in the host-bootstrap chunk (roadmap chunk 6) decides it, with
numbers instead of hope. The result goes in a **new ADR that supersedes this
one's cap section**: accepted ADRs are immutable (ADR index).

Shedding order at runtime: Pyroscope off (if it's running) → lower trace
sampling → lower HPA max replicas.

## Consequences

- The "kill a pod" demo shows **restart + backlog behaviour on one node**: the
  Deployment controller recreates the pod, JetStream holds and redelivers. It
  does not show rescheduling to another node. All public writeups say so.
- Limits are estimates until measured. The first deployed chunks replace the
  Steady column with real numbers, and limits get re-derived from them.
- Requests == limits means the scheduler reserves the full limit. On one node
  with no other k8s tenants that costs nothing.
- `Recreate` makes single-replica rollouts a short outage (the old pod is gone
  before the new one is ready). That includes the public route on a cloudflared
  config change. `maxSurge: 0` makes scaled rollouts briefly drop one replica.
  Fine for a demo, and visible on the dashboards.

## Rejected alternatives

- **Full Kubernetes (kubeadm)**: more RAM for no story gain on one node.
- **Docker Compose / Coolify-native**: no pod lifecycle, no HPA, which is half
  the demo.
- **k3s bundled traefik / servicelb**: fights Coolify for 80/443.
- **Guaranteed QoS (CPU requests == limits too)**: `oom_score_adj` −997 would
  make the kernel kill the box's other tenants (MC) before us, and CPU limits
  would throttle the workload under load.
