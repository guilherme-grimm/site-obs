# 0002 — GitOps: Flux, not ArgoCD

**Status:** Accepted

## Context

Delivery is part of the artifact: the cluster state must be readable in a public
repo, and every change must be a commit. The RAM cap (ADR 0001) is 3.25Gi, k3s included.

## Decision

- **Flux v2**, bootstrapped with `flux bootstrap github` against this repo.
  Bootstrap writes its own manifests into `deploy/clusters/grimm0/flux-system/`
  and registers a read-only deploy key.
- Default controllers only: source, kustomize, helm, notification. **No image
  automation controllers**; image bumps are explicit commits (ADR 0007).
- Layout:
  - `deploy/clusters/grimm0/`: entrypoint, `Kustomization` objects only.
  - `deploy/infrastructure/`: NATS, OpenBao, ESO, telemetry, Grafana,
    cloudflared. Reconciled first.
  - `deploy/apps/`: edge, consumer, k6. `dependsOn` infrastructure.
- Third-party components install via `HelmRelease` with **pinned chart
  versions**; our own workloads are plain Kustomize.
- No secrets in Git, ever. Secret material arrives via ESO (ADR 0006).

## Consequences

- Rollback is `git revert` + reconcile, matching the project's commit rules.
- Drift is corrected automatically; manual `kubectl edit` is temporary by
  design. Debugging means suspending the relevant Kustomization first.
- Flux has no UI. Reconciliation status goes into Grafana (Flux exports
  Prometheus metrics), and that panel is part of the meta dashboard.

## Rejected alternatives

- **ArgoCD**: the UI is nice and the RAM isn't. Estimated 0.5–1Gi with
  repo-server + redis + application controller, a third of the whole cap.
- **Push-based CI deploys (`kubectl apply` from Actions)**: needs cluster
  credentials in CI and isn't GitOps.
