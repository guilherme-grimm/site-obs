# 0008 — Load tests: in-cluster k6 as SLO gates, email alerts

**Status:** Accepted

## Context

Load runs on a schedule, not constantly; the VPS is shared. A run is both a
benchmark and an **SLO check**: if the system misses its objectives, the run
fails and someone hears about it.

## Decision

- **k6** running **in-cluster** as a Kubernetes `CronJob`, nightly, at a low
  traffic hour for the box. Scenarios live in `load/` and hit the edge's
  ClusterIP over gRPC.
- **Thresholds are the SLOs** (e.g. p99 latency, error rate). A breached
  threshold makes k6 exit non-zero, so the Job fails. Exact objectives decided
  in the load chunk, after the first baseline runs.
- Results stream to VictoriaMetrics via k6's **Prometheus remote-write
  output**, tagged with a per-run `testid`, so each run is queryable and
  comparable.
- **SLO / error-budget dashboard** computes pass/fail and burn per run from
  those metrics, plus the services' own metrics during the run window.
- **Alerting:** Grafana alert rules on the SLO queries, delivered by **email**
  (Grafana SMTP). SMTP provider chosen in the load chunk; credentials live in
  OpenBao (ADR 0006).
- k6 runs in the lowest PriorityClass with a memory limit (ADR 0001).

### Chaos

- **Manual and admin-only in v1**: `kubectl delete pod` over Tailscale
  (ADR 0004), timed during a k6 run. Each deliberate break gets a short
  postmortem on guilherme.systems.
- Scheduled/automated chaos is deferred to a dedicated later phase.

## Consequences

- **In-cluster load measures the service, not the internet path.** No Cloudflare,
  no WAN latency. Dashboards and writeups label numbers as
  "in-cluster load, no network hop".
- k6 competes for the same 4 cores as the system under test; absolute
  throughput numbers are about this box, not about the design's ceiling. Say so.

## Rejected alternatives

- **vegeta**: no scenarios, no thresholds-as-gates.
- **Load through the public tunnel**: measures Cloudflare and spends its
  quota; also exposes the edge publicly, which is not the plan.
- **k6 Operator**: another controller for a single nightly Job; a CronJob is
  enough.
