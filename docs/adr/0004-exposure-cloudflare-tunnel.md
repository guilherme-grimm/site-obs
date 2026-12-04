# 0004 — Exposure: Cloudflare Tunnel; the public route is the feature flag

**Status:** Accepted

## Context

Coolify's traefik owns host ports 80/443. The `guilherme.systems` zone is on
Cloudflare. Only Grafana is public, as an anonymous **viewer-only** org;
admin and editing are never reachable from the internet.

## Decision

- **cloudflared** runs in-cluster as a Deployment and opens outbound
  connections to Cloudflare. No host ports, no firewall changes, Coolify's
  traefik is never touched.
- **Locally-managed tunnel**: ingress rules live in Git as cloudflared config;
  the tunnel credentials JSON lives in OpenBao and is synced in by ESO
  (ADR 0006).
- Public hostname: `dashboard.guilherme.systems`, a proxied CNAME to
  `<tunnel-id>.cfargotunnel.com`.
- **Hardening at the edge of the tunnel**: ingress rules return 404 for Grafana
  login paths (`/login`, `/api/login`, ...) on the public hostname, so even the
  login form is not reachable publicly. Anonymous users get the Viewer role in
  a dedicated public org; write APIs are denied by role anyway.
- **Admin path:** Tailscale to the host, then `kubectl port-forward` to Grafana.
  The same path is used for manual chaos (`kubectl delete pod`). Nothing
  admin-only is exposed through the tunnel.

### The feature flag

The project rule is "user-visible behaviour ships behind a flag". For an infra
project the user-visible surface is the public URL, so:

- **Flag off** (default until dashboards are worth looking at): no public
  hostname rule in the cloudflared config (catch-all `http_status:404`) and no
  DNS record. Everything runs and is reachable over Tailscale only.
- **Flag on**: one commit adds the hostname ingress rule; the DNS record is
  created once (`cloudflared tunnel route dns`, documented in the runbook).
- **Kill switch**: revert that commit; Flux reconciles and the public route
  returns 404 within a minute.

## Consequences

- Cloudflare becomes a dependency for public reachability (it already is for
  DNS). If Cloudflare is down, the dashboard is down; the system isn't.
- The DNS record is created outside Git in v1. Managing it as code (Terraform
  or a DNS controller) is a later, optional chunk.

## Rejected alternatives

- **Route through Coolify's traefik** (file provider → host port): works, but
  couples us to Coolify's proxy config, which Coolify upgrades may overwrite,
  and needs a host port bound for the cluster.
- **Cloudflare Access for admin instead of Tailscale**: possible later; one
  admin path is enough for now.
- **Remotely-managed tunnel** (config in the Cloudflare dashboard): ingress
  rules would live outside Git.
