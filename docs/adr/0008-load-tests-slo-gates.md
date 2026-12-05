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
- **Never retried, created at most 30 minutes late, not meant to overlap**
  (both bounds qualified below):
  `backoffLimit: 0` (the Job default of 6 would re-run a failed load test up
  to six times on a shared box), `restartPolicy: Never`,
  `concurrencyPolicy: Forbid`, an `activeDeadlineSeconds` cap on runtime, and
  **`startingDeadlineSeconds: 1800`**. A run can start up to 30 minutes after
  its scheduled time, for example when the controller was briefly down; past
  that it's skipped. `startingDeadlineSeconds` bounds Job *creation* only; a
  Pod can still sit pending after that. `activeDeadlineSeconds` counts from
  the Job's start, pending time included, and kills the run when it expires.
  So the schedule's low-traffic window must cover **`startingDeadlineSeconds`
  + `activeDeadlineSeconds`** after the scheduled time: the worst case, a Job
  created 30 minutes late that runs to its deadline, still ends off-peak. A
  failed run is a result, not something to retry.
- **Not exactly-once.** Kubernetes creates CronJob Jobs "approximately once"
  per schedule and can occasionally create two (or none). `Forbid` makes
  overlap unlikely, not impossible: the controller can miss an active Job it
  hasn't observed yet, and its source says concurrency is "theoretically
  possible" under `Forbid`. It also doesn't stop back-to-back runs. Accepted
  and detected: each run carries its own `testid`, the SLO dashboard counts
  runs per night, and a second run, overlapping or not, is flagged instead of
  silently averaged in. Two overlapping k6 pods are **outside the budget**:
  the second adds 300Mi, so the run peak goes from 3294Mi to 3594Mi, above
  the 3.25Gi (3328Mi) cap of ADR 0001. Accepted only because it needs the
  controller race above, and such a night is already flagged.
- **Thresholds are the SLOs** (e.g. p99 latency, error rate). A breached
  threshold makes k6 exit non-zero, so the Job fails. Exact objectives decided
  in the load chunk, after the first baseline runs.
- Results stream to VictoriaMetrics via k6's **Prometheus remote-write
  output**, tagged with a per-run `testid`, so each run is queryable and
  comparable.
- **SLO / error-budget dashboard** computes pass/fail and burn per run from
  those metrics, plus the services' own metrics during the run window.
- **Alerting:** Grafana alert rules, delivered by **email** (Grafana SMTP).
  SMTP provider chosen in the load chunk; credentials live in OpenBao
  (ADR 0006). Three rules, because the SLO queries alone go silent exactly
  when data is missing:
  1. **SLO breach**: the SLO queries over the run's k6 metrics.
  2. **Run failed**: the k6 Job failed (`kube_job_status_failed` from
     kube-state-metrics). Fires on a threshold breach even if remote-write
     lost the run's samples.
  3. **Run missing**: no k6 samples in the expected nightly window
     (`absent_over_time`). Catches a CronJob that never ran.
- k6 runs in the lowest PriorityClass with a memory limit (ADR 0001).

### Chaos

- **Manual and admin-only in v1**: `kubectl delete pod` over Tailscale
  (ADR 0004), timed during a k6 run. Each deliberate break gets a short
  postmortem on guilherme.systems.
- Scheduled/automated chaos is deferred to a dedicated later phase.

## Consequences

- **In-cluster load measures the service, not the internet path.** No Cloudflare,
  no WAN latency. Dashboards and writeups label numbers as
  "in-cluster load, no WAN hop". Requests still cross the cluster network
  (Service → pod), so that latency is included.
- k6 competes for the same 4 cores as the system under test; absolute
  throughput numbers are about this box, not about the design's ceiling. Say so.

## Rejected alternatives

- **vegeta**: no scenarios, no thresholds-as-gates.
- **Load through the public tunnel**: measures Cloudflare and spends its
  quota; also exposes the edge publicly, which is not the plan.
- **k6 Operator**: another controller for a single nightly Job; a CronJob is
  enough.
