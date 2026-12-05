# Roadmap

Sequential PRs, merged in order, each reviewed before the next starts. Code PRs
target ~400 diff lines (500 hard cap); docs are flexible.

**Class:** trivial / grunt / hard, or docs (prose only, no line cap). **Domain:** owned (Go) or exploratory
(everything k8s/infra: guided build, read-along walkthrough of every diff).
**Author:** *op* = operator hand-codes the first working version;
*agent* = agent implements, operator writes the skeleton when exploratory.

Public exposure is the feature flag (ADR 0004). cloudflared isn't deployed
before chunk 14, and chunk 14 turns the flag on only in its second commit.

## v1

| # | Chunk | Class | Domain | Author | ADRs |
|---|---|---|---|---|---|
| 1 | Foundation docs: ADRs, roadmap, README | docs | — | agent | all |
| 2 | **Edge**: proto, gRPC server, JetStream publish w/ acks + `Nats-Msg-Id`, OTel spans + `traceparent` header injection, `/metrics`, pprof | hard | owned | op | 0003, 0005 |
| 3 | **Consumer**: durable pull, explicit ack, trace extraction, metrics, simulated work | grunt | owned | agent | 0003, 0005 |
| 4 | **Local loop**: compose (NATS, VictoriaMetrics, VictoriaTraces, Grafana) + end-to-end smoke test | grunt | exploratory | agent | 0005 |
| 5 | **CI**: test on PR, build + push to GHCR on `main`, SHA tags | grunt | exploratory | agent | 0007 |
| 6 | **Host bootstrap**: k3s install script (flags, secrets encryption, network policy on, kubelet reservations), CIDR check vs Coolify; **host re-snapshot** (free RAM with the MC server at its observed peak) and measured k3s + system-pod memory, recorded with the Pyroscope decision in a new ADR superseding 0001's cap section | hard | exploratory | op | 0001 |
| 7 | **Flux**: bootstrap, `deploy/` layout, namespaces, LimitRanges, PriorityClasses | grunt | exploratory | agent | 0001, 0002 |
| 8 | **Secrets**: OpenBao (static seal) + ESO + Kubernetes auth + NetworkPolicy, runbook | hard | exploratory | op | 0006 |
| 9 | **Workloads**: NATS JetStream HelmRelease, stream/consumer config, edge + consumer manifests | grunt | exploratory | agent | 0003 |
| 10 | **Metrics**: VictoriaMetrics + vmagent + node_exporter + cAdvisor + kube-state-metrics, 30d; cAdvisor memory measured against its 160Mi limit (shed on any OOM kill/restart or peak above 90%, ADR 0005) | grunt | exploratory | agent | 0005 |
| 11 | **Traces**: VictoriaTraces + OTLP wiring, 7d | grunt | exploratory | agent | 0005 |
| 12 | **Grafana as code** (private, Tailscale only): datasources, correlations, anonymous public org prepared | grunt | exploratory | agent | 0004, 0005 |
| 13 | **Dashboards**: per-service + whole-VPS | grunt | exploratory | agent | 0005 |
| 14 | **Exposure**: commit 1 cloudflared + auth-stripping proxy + Grafana hardening (flag off); proxied DNS record created (only the 404 catch-all behind it); `kill-dashboard` WAF rule (exempting one test IP) created, tested and **left enabled**; then `scripts/exposure-acceptance.sh` and `scripts/kill-dashboard.sh` written and run; `docs/runbooks/exposure.md` records the out-of-Git DNS record and WAF rule; pre-flag acceptance over Tailscale. Commit 2 hostname ingress rule (flag on), post-flag acceptance from the test IP with the rule on, rule disabled only after it passes | hard | exploratory | op | 0004 |
| 15 | **Load + SLO**: k6 scenarios, CronJob, thresholds, SLO dashboard, email alerting | hard | exploratory | op | 0008 |
| 17 | **Autoscaling**: CPU HPA for edge + consumer | grunt | exploratory | agent | 0001 |
| 18 | **First demo**: manual kill-a-pod during a k6 run + postmortem | docs | — | op | 0008 |

Chunk 16 is conditional and listed below the v1 table. Chunks that turn out
bigger than the cap split by concern (e.g. 2 → proto +
server, then JetStream publish, then telemetry).

## Conditional (decided by the bootstrap re-snapshot, ADR 0001)

| # | Chunk | Class | Domain | Author | ADRs |
|---|---|---|---|---|---|
| 16 | **Profiles**: Pyroscope + Go SDK push + profiles dashboard. Only if the box can give a 3.6Gi budget | grunt | exploratory | agent | 0001, 0005 |

## v2 (not scheduled)

- KEDA scaling on JetStream backlog (replaces/augments CPU HPA)
- Scheduled chaos experiments
- OTel Collector (tail sampling) if trace volume demands it
- Backups for VictoriaMetrics / OpenBao PVCs
- DNS as code; supply-chain extras (SBOM, cosign)
- graph-go autodiscovery of the deployment topology
- VictoriaLogs
