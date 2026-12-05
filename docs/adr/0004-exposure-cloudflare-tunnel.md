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
- **Every public request is anonymous, whatever credentials it carries.**
  Blocking `/login` alone isn't enough: Grafana accepts HTTP Basic auth on any
  `/api/*` path by default, and session cookies or service-account bearer
  tokens would work through the tunnel too. So, in layers:
  1. **Auth-stripping proxy** between cloudflared and Grafana (small nginx or
     Caddy, config in Git): removes `Authorization` and `Cookie` request
     headers and returns 404 for login paths (`/login`, `/api/login`, ...).
     cloudflared's public hostname rule points at the proxy, never at Grafana
     directly.
  2. Grafana `[auth.basic] enabled = false`. The admin logs in through the
     form over the port-forward path, never with Basic auth. Form login
     stays enabled: it's the admin's only method, and the proxy returns 404
     for its paths on the public route (layer 1).
  3. Anonymous users get the Viewer role in a dedicated public org; write APIs
     are denied by role.
  - **Exposure acceptance test (requirements; the script is
    `scripts/exposure-acceptance.sh`, written and run in chunk 14).** Scope: it
    covers every credential carrier Grafana accepts in this configuration,
    which is why the configuration is part of the requirement:
    - **Precondition:** `auth.basic` and every other Grafana auth method
      except form login stay off (`auth.basic`, `auth.proxy`, `auth.jwt`,
      OAuth providers, anonymous admin). The test logs in through the form
      over the admin path, reads the effective settings from the admin API,
      and fails if any is enabled. This is what
      verifies layer 2: through the proxy, a Basic header is stripped along
      with every other `Authorization` value, so no case below can tell
      whether `auth.basic` is off. Enabling one later means adding its case
      here first.
    - **Credential cases**, each sent to `/api/admin/settings` with
      `Host: dashboard.guilherme.systems`: Basic auth as admin and an admin
      service-account bearer token (prove the proxy strips
      `Authorization`); a live admin `grafana_session` cookie (proves the
      proxy strips `Cookie`). **Pass:** each returns 401 or
      403.
    - **Positive case:** an anonymous request for a public dashboard returns
      200.
    - **Fail-closed:** any other status (including a connection failure or a
      timeout), any unset input, or a tunnel/port-forward that isn't confirmed
      up before the first request **fails the test**. "Not 200" is not a pass.
    - **No secret in argv:** credentials are passed through files or stdin,
      never on the command line, where `ps` would show them.
    - **Two targets, same cases:** (a) **pre-flag**, over Tailscale, against
      the proxy via port-forward. This gates the flag-on commit. (b)
      **Post-flag**, against `https://dashboard.guilherme.systems`, sent from
      the WAF rule's exempt test IP **while the rule is still enabled**, so
      the public route is tested before anyone else can reach it. This
      catches a flag-on commit that routes around the proxy, which the
      pre-flag target can't see. The rule is disabled only after this pass;
      a failure leaves it on.
- **Admin path:** Tailscale to the host, then `kubectl port-forward` to Grafana.
  The same path is used for manual chaos (`kubectl delete pod`). Nothing
  admin-only is exposed through the tunnel.

### The feature flag

The project rule is "user-visible behaviour ships behind a flag". For an infra
project the user-visible surface is the public URL, so:

- **Before chunk 14**: cloudflared isn't deployed at all. Everything is
  reachable over Tailscale only.
- **Chunk 14 lands in two commits**:
  1. cloudflared + auth-stripping proxy + Grafana hardening, with only the
     catch-all `http_status:404` rule. **Flag off.** The proxied DNS record is
     created here, once (`cloudflared tunnel route dns`, recorded in
     `docs/runbooks/exposure.md`). That's safe, because the only rule behind it is the 404
     catch-all. With traffic now reaching Cloudflare for the hostname, the
     `kill-dashboard` WAF rule is created and tested: a request from any
     other IP gets Cloudflare's 403 instead of the tunnel's 404. It is
     **left enabled**. `scripts/kill-dashboard.sh` runs only after the rule
     exists. The acceptance test's pre-flag target runs here too.
  2. **Flag on**: adds the public hostname ingress rule. That rule *is* the
     flag; the DNS record already exists. The post-flag test runs from the
     exempt IP with the rule on; the rule is disabled only after it passes.
- **How config changes take effect**: cloudflared reads its config file at
  startup only. The config is a Kustomize `configMapGenerator` (hash-suffixed
  name), so any change renames the ConfigMap, changes the Deployment's pod
  template, and rolls out a new connector with the new rules. cloudflared is
  single-replica with `Recreate` (ADR 0001), so the old connector terminates
  **before** the new one starts: a config change is a short public outage, not
  an overlap. Updating a ConfigMap in place would leave the running connector
  on the old rules.
- **Kill switch, normal**: revert the flag-on commit. Takes effect within Flux's
  source interval + Kustomization interval + one rollout (minutes; trigger
  with `flux reconcile kustomization exposure --with-source` to skip the wait).
- **Kill switch, emergency (requirements; the runbook script is
  `scripts/kill-dashboard.sh`, written and run in chunk 14).**
  1. **Block at the edge first.** Enable the pre-created Cloudflare WAF custom
     rule `kill-dashboard` (`http.host eq "dashboard.guilherme.systems"
     and not ip.src in {<test IP>}`, action **Block**). The exempt address
     is the single source the acceptance test runs from, recorded in the
     runbook. The rule exists from chunk 14 on, disabled only after a
     post-flag pass. It works whatever state the cluster or Flux is in. The free plan allows 5 custom
     rules; this uses one. It lives outside Git by decision, and
     `docs/runbooks/exposure.md` records it.
  2. **Then clean up the cluster, with the route already blocked.** Suspend the
     `exposure` Kustomization and scale cloudflared to 0. **Pass condition:**
     no cloudflared pods exist, counted by label, across one full Kustomization
     `timeout`. An in-flight reconcile can re-apply the Deployment after the
     suspend, so the check repeats the scale-down until it holds. Replica
     fields aren't the check, because `status.replicas` is omitted at 0.
  3. **Recover only through Git.** Push the revert of the flag-on commit and
     refresh the `flux-system` source. Confirm that the source revision **is
     the revert** before resuming `exposure`. Resuming first re-applies the
     cached flag-on revision.
  4. **Re-open in a fixed order:** (a) the pre-flag test passes against the
     proxy; (b) merge the new flag-on commit, reconcile `exposure` with its
     source, and wait until the new cloudflared pod is Ready; (c) run the
     post-flag test from the exempt test IP, with the rule still enabled;
     (d) disable the rule only if it passes. The public route is never open
     to everyone before it has passed.

  **Last resort**, if Cloudflare's dashboard itself is unavailable: delete the
  `dashboard` DNS record via the API. This is slower, because resolvers cache
  it until the TTL expires.

## Consequences

- Cloudflare becomes a dependency for public reachability (it already is for
  DNS). If Cloudflare is down, the dashboard is down; the system isn't.
- The DNS record and the `kill-dashboard` WAF rule are created outside Git in
  v1. Both are recorded (record id, rule name and expression with the
  exempt test IP, how to toggle it) in `docs/runbooks/exposure.md`, delivered in chunk 14. Managing them as
  code (Terraform or a DNS controller) is a later, optional chunk.

## Rejected alternatives

- **Route through Coolify's traefik** (file provider → host port): works, but
  couples us to Coolify's proxy config, which Coolify upgrades may overwrite,
  and needs a host port bound for the cluster.
- **Cloudflare Access for admin instead of Tailscale**: possible later; one
  admin path is enough for now.
- **Remotely-managed tunnel** (config in the Cloudflare dashboard): ingress
  rules would live outside Git.
