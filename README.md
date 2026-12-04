# site_obs — the portfolio that runs

> Status: **concept doc** — idea, architecture sketch, constraints and decisions.
> Detailed engineering (manifests, images, configs, build order) happens in a
> dedicated session later. This file is the anchor for that session.

## Why

The static portfolio ([guilherme.systems](https://guilherme.systems)) tells stories:
one event enters → 800/s per pod → pods scale → kill a pod → every hop visible.
This project makes those stories **live**. A miniature of the same event-driven
pipeline runs on the VPS, deployed via GitOps, load-tested on a schedule, with
public dashboards as receipts — hosted at **dashboard.guilherme.systems**.

Career framing: this is the artifact for the *production engineer / full-cycle
ownership* positioning — proof of "I build it, I run it, I instrument it."
LinkedIn Featured material; the URL does the talking.

## Concept

A small Go distributed system mirroring the C6 ingest story at toy scale:

- **gRPC edge** (ingest) → **NATS** → **consumers** (process/ack)
- 3 producer pods, 2 consumer pods (HPA can grow/shrink them)
- Deliberate failure demos: kill a pod mid-burst, watch NATS absorb the backlog,
  watch the scheduler bring it back — mirroring case file 04
- Load runs on a schedule (k6, nightly-ish), not constantly — the VPS is shared

The Go service is just the workload that generates telemetry. The product is
the **operating story**: GitOps delivery, SLO-gated load tests, live profiling,
public dashboards, and short postmortems published when things get broken on
purpose.

## Live VPS constraints (snapshot 2026-11-30)

Box: Hostinger KVM 4 (`ssh grimm0`), 4 cores, 15Gi RAM, 194G disk.

| Metric | Value |
|---|---|
| RAM total / used | 15Gi / 9.3Gi |
| RAM available | **~5.7Gi** |
| Swap | 8Gi, barely touched |
| Load (4 cores) | ~1.5 |
| Disk free | 78G (60% used) |

Existing tenants: Coolify stack + traefik, Foundry, Umami, 4× Teamspeak, MC
server (spikes to ~7Gi when fully loaded — the box's main RAM competitor).
**RAM budget for this project: cap ~2.5Gi total for the whole stack.**

## Stack decisions (made so far)

- **k3s**, not full k8s — single node; the story is pod lifecycle + HPA, not
  multi-node scheduling
- **VictoriaMetrics**, not Prometheus — same query language, Grafana doesn't
  care, fraction of the RAM. Confirmed preference.
- **Pyroscope** for continuous profiling — the flame graphs under k6 load are
  the best part of the demo (fallback if RAM-tight: Parca)
- **k6** over vegeta — scenarios + thresholds as SLO gates; a failed threshold
  fails the run and notifies. Sits on a cron, results land on the dashboard.
- **gRPC** internal transport (REST/OpenAPI is already all over the résumé;
  gRPC + protobuf adds the new keyword)
- **Grafana exposure**: public **viewer-only** anonymous org at
  dashboard.guilherme.systems; admin/editing only over Tailscale, never public
- **GitOps**: manifests in a public repo from day one, deployed via ArgoCD/Flux
  (or k3s-side equivalent) — the repo is part of the artifact

## Dashboards

1. **Per-service** — ingest gRPC rates, latency p50/p95/p99, NATS publish lag,
   consumer ack rate, queue depth
2. **SLO / error-budget** — the run's thresholds over time (p99 < X, error
   rate < Y), burn rate, pass/fail per nightly k6 run
3. **Whole VPS** — node_exporter + cAdvisor: everything on the box, including
   the other tenants (typer, the sites, MC when it runs) — makes the meta
   dashboard real instead of demo-only
4. **Profiles** — Pyroscope CPU flame graphs, visibly changing during load runs

Synergy: graph-go can autodiscover the whole deployment and render the live
topology — same domain family, cross-links the OSS project.

## Known risks / open questions (resolve in engineering mode)

- **Traefik conflict**: Coolify's proxy owns 80/443 on the host. k3s ships its
  own traefik — must be disabled and routed behind the existing proxy, or the
  demo exposed another way. Needs a concrete decision.
- DNS for dashboard.guilherme.systems (and where the zone is managed).
- VM retention limits so metrics don't eat the 78G free disk (e.g. 30d).
- MC server RAM spikes vs the ~5.7Gi available — define eviction/fallback
  priorities, maybe memory limits on demo namespaces.
- Whether OTel traces are in v1 or deferred (VM covers metrics; tracing adds
  a collector + backend — RAM question).
- Single-node k3s: what exactly the "kill a pod" demo shows (restart/backlog
  behavior, not rescheduling across nodes) — phrase claims honestly.

## Deliverables / artifacts

- Public GitOps repo (app + manifests + k6 scenarios)
- dashboard.guilherme.systems — public, viewer-only
- Short postmortem-style writeups on guilherme.systems ("I killed the consumer
  mid-burst and here's what the dashboard did") — the underrated half

## Explicitly deferred to engineering mode

k3s install specifics, namespace/repo layout, image choices and versions,
Grafana provisioning-as-code, k6 scenario design, HPA trigger metrics
(CPU vs NATS backlog depth), exact resource requests/limits per pod, build
order and milestones.
