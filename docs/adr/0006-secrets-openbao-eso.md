# 0006 — Secrets: OpenBao + External Secrets Operator

**Status:** Accepted

## Context

The repo is public from day one. Secret material exists (cloudflared tunnel
credentials, Grafana admin password, SMTP credentials, later API keys) and must
never land in Git, encrypted or otherwise. The goal is a production-shaped
pattern: a secrets manager as the source of truth, workloads receiving secrets
by injection, access scoped per consumer.

## Decision

- **OpenBao** (open-source Vault fork, MPL-2.0, Linux Foundation) as the
  secrets manager, single instance in-cluster.
  - Version: **≥ 2.7.1**. Storage: **PebbleDB** backend on a local-path PVC.
    OpenBao 2.7.0 (2026-09-23) removed the `file` backend that most older
    single-node guides use; PebbleDB is its non-HA, durable replacement (and
    the default in 2.7.1's **Linux package** config). The Helm chart's storage
    stanza is set explicitly to PebbleDB, not left to a default. Single node,
    so Raft's HA buys nothing.
  - **Static-key auto-unseal** (`seal "static"`): the 32-byte unseal key is
    mounted from a Kubernetes Secret, so OpenBao unseals itself after restarts
    and reboots. Shamir unseal would leave the demo broken after every reboot
    until a human typed key shares.
  - `bao operator init` yields **recovery keys + root token**: stored offline
    (password manager), never on the box. The root token is used once to
    configure auth and policies, then revoked.
  - KV v2 at `secret/`, one path prefix per consumer
    (`secret/cloudflared/*`, `secret/grafana/*`, ...).
- **External Secrets Operator** syncs OpenBao values into ordinary Kubernetes
  Secrets that workloads mount as env or files.
  - Uses ESO's **native `openbao` provider** with `auth.kubernetes` (added in
    external-secrets PR #6591, merged 2026-08-13; first released in
    **v2.10.0**, 2026-08-28). Pin ≥ v2.10.0.
  - **Maturity:** ESO's support matrix lists the `openbao` provider as
    **alpha** and **read-only** (no PushSecret). Read-only is all this
    project needs. Alpha means re-reading release notes before every ESO bump.
    **Fallback** if it breaks: ESO's `vault` provider against OpenBao's
    Vault-compatible API, with a `serviceAccountRef` on **every** SecretStore
    (never the controller's own token). That keeps the same per-namespace
    identity, enforced by convention instead of by the provider.
  - **Per-namespace identity**: each namespace gets a namespaced `SecretStore`
    with `serviceAccountRef` pointing at a ServiceAccount in that namespace.
    ESO requests a token for it (TokenRequest), and OpenBao validates it
    through TokenReview. The provider rejects using the controller's own
    token, which is why it's chosen over the `vault` provider. With one shared
    controller identity, per-namespace roles would scope nothing.
  - One OpenBao role per namespace, bound to that namespace's ServiceAccount,
    with a read-only policy on that namespace's path prefix. No static OpenBao
    token stored anywhere.
  - Namespaced `SecretStore`s only, no `ClusterSecretStore`, so one namespace
    can't reference another's role.
  - Controller only (webhook and cert-controller disabled) to save RAM.
- **Bootstrap secrets that live outside OpenBao**, created by hand once and
  documented in the runbook:
  1. the OpenBao unseal-key Secret (backed up offline **before** first start;
     losing it locks the storage forever, recovery keys don't help);
  2. the Flux deploy key (created by `flux bootstrap`).

## Consequences

- Honest threat model: the unseal key and the encrypted barrier sit on the same
  node. Anyone with root on the node owns everything regardless; k3s
  `--secrets-encryption` (ADR 0001) covers Secrets at rest in the datastore.
  What this buys: no secrets in Git, one audited source of truth, scoped
  access, rotation without redeploying manifests, and the same
  ExternalSecret → Secret contract a real cluster with a real KMS would use.
- Moving to a stronger trust root later (cloud KMS, transit from another
  OpenBao) changes the seal stanza, not the consumers.
- OpenBao data has no backup in v1. Every secret in it can be regenerated at its
  source (Cloudflare, SMTP provider), so loss is an inconvenience, not a
  disaster. The unseal key backup is non-negotiable.
- Plain-HTTP listener inside the cluster in v1; a NetworkPolicy limiting
  `:8200` to ESO's namespace is part of the secrets chunk.

## Rejected alternatives

- **SOPS + age with Flux**: simple and Flux-native, but secrets live encrypted
  in Git and there's no injection or access-scoping story.
- **HashiCorp Vault**: BSL-licensed since 2023; OpenBao is the API-compatible
  open-source path.
- **Infisical self-hosted**: needs Postgres + Redis; too much RAM.
- **Vault/OpenBao Agent injector**: a sidecar per pod multiplies RAM; ESO is one
  controller for the whole cluster.
- **Sealed Secrets**: same "encrypted in Git" model as SOPS.
