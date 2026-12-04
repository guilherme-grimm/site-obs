# 0007 — Images: GitHub Actions → GHCR, SHA tags, explicit bumps

**Status:** Accepted

## Context

Flux pulls desired state from Git (ADR 0002). Images need a registry and a
versioning scheme where "what's running" is answerable from the repo alone.

## Decision

- **GitHub Actions** builds on push to `main` (and runs tests on PRs).
- Images pushed to **GHCR**: `ghcr.io/guilherme-grimm/site-obs/{edge,consumer}`.
  GHCR creates a package **private** on first publish. **One-time runbook step
  per package:** after the first CI
  push, Package settings → Change visibility → Public (irreversible). From
  then on the cluster pulls anonymously, with no pull secret. Until it's done,
  pods sit in `ImagePullBackOff`. The CI chunk's acceptance check is an
  anonymous `docker pull` of each image.
- **Tags are the full git SHA.** `latest` is never referenced by a manifest.
- Multi-stage build → distroless static base, non-root. Platform `linux/amd64`
  (confirm with `uname -m` on the host during bootstrap).
- **Deploys are explicit commits** that bump `images[].newTag` in
  `deploy/apps/*/kustomization.yaml`. CI may open that PR; a human merges it.
- Supply-chain extras (SBOM, cosign signatures, provenance) are a later chunk,
  not v1.

## Consequences

- `git log deploy/apps` is the deploy history; rollback is reverting a bump.
- One extra commit per deploy. That's the point.

## Rejected alternatives

- **Flux image automation** (image-reflector + image-automation controllers):
  more RAM, and Flux writing commits to `main` blurs who deployed what.
- **Docker Hub**: rate limits, and GHCR sits next to the code.
- **Mutable tags (`latest`, `main`)**: "what's running" stops being answerable.
