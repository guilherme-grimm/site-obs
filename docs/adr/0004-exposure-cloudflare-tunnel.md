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
     form over the port-forward path, never with Basic auth.
  3. Anonymous users get the Viewer role in a dedicated public org; write APIs
     are denied by role.
  - **Acceptance test (chunk 14), before the flag goes on.** It gates commit
    2. Run it over Tailscale against the **proxy**; names are the planned
    ones, fixed in chunk 14:

    ```sh
    kubectl -n exposure port-forward svc/public-proxy 8080:80 &
    H='Host: dashboard.guilherme.systems'; U=http://localhost:8080
    # each credential path must NOT reach admin: expect 401/403, never 200
    curl -s -o /dev/null -w '%{http_code}\n' -H "$H" -u "admin:$ADMIN_PW"                   $U/api/admin/settings
    curl -s -o /dev/null -w '%{http_code}\n' -H "$H" -H "Authorization: Bearer $SA_TOKEN"  $U/api/admin/settings
    curl -s -o /dev/null -w '%{http_code}\n' -H "$H" -H "Cookie: grafana_session=$ADMIN_SESSION" $U/api/admin/settings
    # and anonymous viewing still works: expect 200
    curl -s -o /dev/null -w '%{http_code}\n' -H "$H" $U/api/dashboards/uid/$PUBLIC_DASH_UID
    ```

    `$ADMIN_SESSION` is a live admin `grafana_session` cookie, taken from a
    browser login over the admin port-forward. The cookie check proves the
    proxy strips `Cookie`, not just `Authorization`.
  - **Post-check after flag on:** the same four requests against
    `https://dashboard.guilherme.systems`. Any admin request returning 200
    triggers the emergency kill switch.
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
     catch-all `http_status:404` rule. **Flag off.** The acceptance test above
     runs here, over Tailscale.
  2. **Flag on**: adds the public hostname rule. The DNS record is created once
     (`cloudflared tunnel route dns`, documented in the runbook).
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
- **Kill switch, emergency.** Step 1 is immediate and independent of the
  cluster and of Git. The rest is cleanup, done with the route already
  blocked.
  1. **Enable the pre-created WAF rule.** A Cloudflare WAF custom rule named
     `kill-dashboard`, expression `http.host eq "dashboard.guilherme.systems"`,
     action **Block**, exists from chunk 14 on, **disabled**. Toggling it on
     blocks every public request at Cloudflare's edge within seconds,
     whatever state the cluster or Flux is in. (The free plan allows 5
     custom rules; this uses one. It lives outside Git, by decision; the
     runbook records it.)
  2. `flux suspend kustomization exposure`. This stops *future*
     reconciliations, not one already running.
  3. `kubectl -n exposure scale deploy/cloudflared --replicas=0`.
  4. Confirm the connector is down:
     `kubectl -n exposure get deploy cloudflared -o jsonpath='{.spec.replicas}/{.status.replicas}'`
     must read `0/0`. An in-flight reconcile can still re-apply the
     Deployment, so repeat steps 3–4 until it reads `0/0` across a full
     Kustomization `timeout`. That's safe, because the WAF rule keeps
     blocking the whole time.
  5. Push the revert commit, then `flux reconcile source git flux-system` and
     confirm with `flux get sources git flux-system` that the source revision
     **is the revert**. (`exposure` reads from the `flux-system`
     GitRepository.)
  6. Only then run `flux resume kustomization exposure`. Resuming before the
     source has the revert re-applies the cached flag-on revision.
  7. Disable the WAF rule only once a new flag-on commit has passed the
     acceptance test again.

  **Last resort**, if Cloudflare's dashboard itself is unavailable: delete the
  `dashboard` DNS record via the API. This is slower, because resolvers cache
  it until the TTL expires.

## Consequences

- Cloudflare becomes a dependency for public reachability (it already is for
  DNS). If Cloudflare is down, the dashboard is down; the system isn't.
- The DNS record and the `kill-dashboard` WAF rule are created outside Git in
  v1, both documented in the runbook. Managing them as code (Terraform or a
  DNS controller) is a later, optional chunk.

## Rejected alternatives

- **Route through Coolify's traefik** (file provider → host port): works, but
  couples us to Coolify's proxy config, which Coolify upgrades may overwrite,
  and needs a host port bound for the cluster.
- **Cloudflare Access for admin instead of Tailscale**: possible later; one
  admin path is enough for now.
- **Remotely-managed tunnel** (config in the Cloudflare dashboard): ingress
  rules would live outside Git.
