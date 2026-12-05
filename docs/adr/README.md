# Architecture Decision Records

One decision per file. An ADR is immutable once accepted; to change a decision,
write a new ADR that supersedes it and update the old one's status line.
One exception, already used: PR #2 corrected 0001, 0003–0006 and 0008 in place, fixing
review findings left open when PR #1 merged. The rule applies from then on.

Format: **Status · Context · Decision · Consequences · Rejected alternatives**.

| # | Decision | Status |
|---|---|---|
| [0001](0001-platform-k3s-single-node.md) | Platform: single-node k3s with a designed RAM budget | Accepted |
| [0002](0002-gitops-flux.md) | GitOps: Flux, not ArgoCD | Accepted |
| [0003](0003-bus-nats-jetstream.md) | Message bus: NATS JetStream | Accepted |
| [0004](0004-exposure-cloudflare-tunnel.md) | Exposure: Cloudflare Tunnel; public route is the feature flag | Accepted |
| [0005](0005-telemetry-victoria-stack.md) | Telemetry: VictoriaMetrics + VictoriaTraces (+ Pyroscope, conditional) | Accepted |
| [0006](0006-secrets-openbao-eso.md) | Secrets: OpenBao + External Secrets Operator | Accepted |
| [0007](0007-images-ghcr.md) | Images: GitHub Actions → GHCR, SHA tags | Accepted |
| [0008](0008-load-tests-slo-gates.md) | Load tests: in-cluster k6 as SLO gates, email alerts | Accepted |
