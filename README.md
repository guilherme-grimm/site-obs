# site-obs — the portfolio that runs

A miniature event-driven Go pipeline running on a shared VPS, delivered by
GitOps, load-tested nightly against SLOs, with **public, viewer-only
dashboards as receipts** at `dashboard.guilherme.systems` (not live yet).

> Status: **foundation**. Decisions are recorded in [`docs/adr/`](docs/adr/);
> build order is in [`docs/roadmap.md`](docs/roadmap.md).

## Why

The static portfolio ([guilherme.systems](https://guilherme.systems)) tells
stories: one event enters → 800/s per pod → pods scale → kill a pod → every hop
visible. This project makes those stories **live**: "I build it, I run it, I
instrument it."

The Go service is just the workload that generates telemetry. The product is
the **operating story**: GitOps delivery, SLO-gated load tests, traces across
the bus, live profiling (if the box has room, see ADR 0001), public dashboards, and short postmortems published
when things get broken on purpose.

## Architecture

```
            nightly CronJob
   k6 ────────────────────────┐
                              ▼
                    ┌──────────────────┐   publish + ack    ┌─────────────────┐
                    │ edge (gRPC) ×3   │ ─────────────────▶ │ NATS JetStream  │
                    └──────────────────┘   traceparent hdr  │ stream INGEST   │
                                                            │ (WorkQueue)     │
                    ┌──────────────────┐   durable pull     └─────────────────┘
                    │ consumer ×2      │ ◀──────────────────────────┘
                    └──────────────────┘   explicit ack

  metrics ─▶ vmagent ─▶ VictoriaMetrics ─┐
  traces  ─▶ OTLP ────▶ VictoriaTraces ──┼─▶ Grafana ─▶ cloudflared ─▶ public (viewer-only)
  profiles ─▶ push ───▶ Pyroscope* ──────┘      ▲
                                                └── admin: Tailscale + port-forward

  platform: k3s (single node) · Flux · OpenBao + External Secrets Operator
  * conditional: only if the bootstrap re-snapshot allows a 3.6Gi budget
```

| Concern | Choice | ADR |
|---|---|---|
| Platform | single-node k3s, 3.25Gi RAM budget (enforced limits + k3s allowance) | [0001](docs/adr/0001-platform-k3s-single-node.md) |
| Delivery | Flux | [0002](docs/adr/0002-gitops-flux.md) |
| Bus | NATS JetStream | [0003](docs/adr/0003-bus-nats-jetstream.md) |
| Exposure | Cloudflare Tunnel, public route = feature flag | [0004](docs/adr/0004-exposure-cloudflare-tunnel.md) |
| Telemetry | VictoriaMetrics, VictoriaTraces, Pyroscope (conditional) | [0005](docs/adr/0005-telemetry-victoria-stack.md) |
| Secrets | OpenBao + ESO | [0006](docs/adr/0006-secrets-openbao-eso.md) |
| Images | GitHub Actions → GHCR, SHA tags | [0007](docs/adr/0007-images-ghcr.md) |
| Load / SLOs | in-cluster k6, email alerts | [0008](docs/adr/0008-load-tests-slo-gates.md) |

## Dashboards

1. **Per-service**: edge gRPC rate, latency p50/p95/p99, publish errors,
   consumer ack rate, redeliveries, queue depth.
2. **SLO / error budget**: thresholds per nightly k6 run, burn rate, pass/fail.
3. **Whole VPS**: node_exporter + cAdvisor, every tenant on the box (Coolify
   apps, the sites, the MC server when it runs), not just this project.
4. **Profiles** (conditional, ADR 0001): Pyroscope CPU flame graphs changing
   under load.

## Honest claims

- Single node: "kill a pod" shows **restart + JetStream backlog/redelivery**,
  not rescheduling across nodes.
- Load is generated **in-cluster**: numbers measure the service, not the
  internet path, and k6 shares the 4 cores with the system under test.

## Host

Hostinger KVM 4 (`grimm0`): 4 vCPU, 15Gi RAM, 194G disk, shared with Coolify +
traefik, Foundry, Umami, 4× Teamspeak and a Minecraft server (spikes ~7Gi).
Snapshot 2026-11-30: ~5.7Gi RAM available, 78G disk free, load ~1.5.
This project's budget: **3.25Gi RAM**: our pods' memory limits at HPA max
during a load run, plus one pod of rollout overlap per scaled Deployment, plus an
unenforced allowance for k3s and its system pods.
Pyroscope fits only if the box can give 3.6Gi (breakdown in ADR 0001).

## Repository layout (target)

```
cmd/edge, cmd/consumer   Go binaries (module github.com/guilherme-grimm/site-obs)
internal/                shared Go packages
proto/                   protobuf definitions + generated code
deploy/clusters/grimm0/  Flux entrypoint (bootstrap writes flux-system/ here)
deploy/infrastructure/   NATS, OpenBao, ESO, telemetry, Grafana, cloudflared
deploy/apps/             edge, consumer, k6 CronJob
load/                    k6 scenarios
scripts/                 host bootstrap, run by hand
docs/                    ADRs, roadmap, runbooks, postmortems
```

## Deliverables

- This repo: app + manifests + k6 scenarios, public from day one.
- `dashboard.guilherme.systems`: public, viewer-only.
- Postmortem-style writeups on guilherme.systems ("I killed the consumer
  mid-burst and here's what the dashboard did").
