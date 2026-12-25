# Operations runbook

Day-2 operations for the kfleet hub and agents: configuration, health
probes, upgrades, and troubleshooting. API details live in
[api.md](api.md); security architecture lives in
[authentication.md](authentication.md).

## Environment variables

### Hub (`cmd/hub`)

| Variable | Default | Meaning |
| --- | --- | --- |
| `KFLEET_LISTEN_ADDR` | `:8080` | HTTP listen address. |
| `KFLEET_DB_PATH` | `./kfleet.db` | SQLite database path. Ignored in demo mode, which uses an in-memory database. |
| `KFLEET_LOG_LEVEL` | `info` | Hub log level: `debug`, `info`, `warn`, or `error`. |
| `KFLEET_HEARTBEAT_INTERVAL` | `30s` | Expected agent heartbeat cadence. Three missed intervals mark a cluster unreachable. The hub checks once per interval, so with the default this shows 90 to 120 seconds after the last heartbeat. After a hub start the first check is three intervals later, because agents could not reach a stopped hub. |
| `KFLEET_REGISTRATION_TOKEN` | empty | Static agent registration token. When unset and no token has ever been rotated, agent registration fails closed with `403`. |
| `KFLEET_DEMO_MODE` | `false` | Read-only synthetic demo: in-memory fixture database, mutations rejected with `405`, background workers disabled. See [public-demo.md](public-demo.md). |
| `KFLEET_METRICS_ENABLED` | `true` | Set to `false` to disable the unauthenticated `/metrics` endpoint (it then answers `404`). Must be a boolean. The Helm chart exposes this as `metrics.enabled`. |
| `KFLEET_EVENT_RETENTION` | `2160h` (90 days) | How long operational timeline events are kept. Must be a positive Go duration. |
| `KFLEET_SESSION_DURATION` | `24h` | Login session lifetime. |
| `KFLEET_SESSION_COOKIE_INSECURE` | unset | Set to `true` to drop the `Secure` flag on the session cookie. Local plain-HTTP development only. |
| `KFLEET_BOOTSTRAP_ADMIN_USERNAME` | empty | Username for the first admin account. |
| `KFLEET_BOOTSTRAP_ADMIN_EMAIL` | empty | Email for the first admin account. |
| `KFLEET_BOOTSTRAP_ADMIN_PASSWORD` | empty | Password for the first admin account (12–72 bytes). All three bootstrap variables must be set together, and only when no user exists. |
| `KFLEET_ALERT_WEBHOOK_URL` | empty | Generic webhook endpoint for alert delivery. Empty disables delivery. Must be http(s) without URL user information. |
| `KFLEET_ALERT_WEBHOOK_SECRET` | empty | HMAC secret for webhook signing. Required when the URL is set; the hub refuses to start otherwise. |
| `KFLEET_ALERT_MAX_ATTEMPTS` | `5` | Total delivery attempts before an alert moves to `dead_letter`. |
| `KFLEET_ALERT_RETRY_BASE` | `5s` | Initial retry delay; later delays double up to one hour. |
| `KFLEET_ALERT_POLL_INTERVAL` | `1s` | Poll interval for durable pending deliveries. |

### Agent (`cmd/agent`)

`KFLEET_HUB_URL`, `KFLEET_HUB_TOKEN`, and `KFLEET_CLUSTER_NAME` are required;
the agent exits non-zero naming the missing variable instead of retrying
registration forever.

| Variable | Default | Meaning |
| --- | --- | --- |
| `KFLEET_HUB_URL` | required | Absolute http(s) URL of the hub. The agent does not follow a redirect to another host or port, because it would hand over its token. A redirect from `http://` to `https://` on the default ports works if the proxy answers `307` or `308`. |
| `KFLEET_HUB_TOKEN` | required | Registration token used at `/api/v1/agents/register`. After registration the agent keeps its per-agent token in memory for the process lifetime. |
| `KFLEET_CLUSTER_NAME` | required | Cluster name registered with the hub. |
| `KFLEET_REPORT_INTERVAL` | `30s` | How often a full snapshot is reported. Liveness heartbeats are fixed at 15s. |
| `KFLEET_TENANT_ID` | `default` | Tenant identifier sent with agent traffic. Lowercase letters, numbers, dots, underscores, and hyphens. |
| `KFLEET_CLUSTER_LABELS` | empty | JSON object of labels stored on the cluster record, e.g. `{"environment":"prod","owner":"platform"}`. |
| `KFLEET_HEALTH_ADDR` | `:8081` | Listen address for the agent's `/healthz` and `/readyz` probes. |
| `KFLEET_LOG_LEVEL` | `info` | Agent log level: `debug`, `info`, `warn`, or `error`. |
| `KFLEET_HUB_CA` | unset | PEM-encoded CA bundle (one or more certificates) used to verify the hub's TLS certificate. Unset means system roots, which is correct for publicly trusted certificates. Must contain at least one valid PEM certificate. |
| `KUBECONFIG` | inherited | Kubernetes credentials for the in-cluster or kubeconfig-based collector. |

#### Agents behind a proxy

The agent honors `HTTP_PROXY`, `HTTPS_PROXY`, and `NO_PROXY`, also for the log
WebSocket. The chart has no value for them, so set them on the Deployment after
the first install:

```bash
kubectl -n kfleet-system set env deploy/kfleet-agent \
  HTTP_PROXY=http://proxy.example.com:3128 \
  HTTPS_PROXY=http://proxy.example.com:3128 \
  'NO_PROXY=$(KUBERNETES_SERVICE_HOST)'
```

`$(KUBERNETES_SERVICE_HOST)` is the address of the cluster's own API server.
Without it, the agent reads its cluster through the proxy too. Add the hub's host
name when the agent should reach the hub directly, for example
`,kfleet-hub.kfleet-system.svc` for a hub in the same cluster. `helm upgrade`
keeps the variables.

This restarts the pod, and the hub refuses a restarted agent whose cluster it
already knows. If the agent has reached the hub before, first stop it
(`kubectl -n kfleet-system scale deploy/kfleet-agent --replicas=0`) and remove its
cluster in the hub. Then set the variables, scale back to 1, and approve it again.

### MCP server (`cmd/mcp`, or `cmd/hub mcp`)

| Variable | Default | Meaning |
| --- | --- | --- |
| `KFLEET_HUB_URL` | required | Hub base URL the MCP server calls. With credentials, redirects follow the same rule as for the agent. |
| `KFLEET_HUB_USERNAME` | required | Hub user for the MCP server. Use a dedicated `read_only` account. Not needed for a demo-mode hub. |
| `KFLEET_HUB_PASSWORD` | required | Password for that user. Not needed for a demo-mode hub. |

### `kfleet` CLI (`cmd/kfleet`)

| Variable | Default | Meaning |
| --- | --- | --- |
| `KFLEET_CLUSTERS` | `3` | Default cluster count for `kfleet quickstart`. For `kfleet cleanup`, `0` means all clusters in the saved state. |
| `KFLEET_HUB_PORT` | `8080` | Local hub port for `kfleet quickstart`. |
| `KFLEET_ADMIN_USERNAME` | `admin` | Admin username used by `kfleet quickstart`. |
| `KFLEET_ADMIN_PASSWORD` | generated | Admin password used by `kfleet quickstart`; a random one is generated and saved to local state when unset. |
| `KFLEET_VERSION` | detected | Overrides the release version that `kfleet quickstart` installs. `kfleet version` always prints the version of the binary. |

### Webhook receiver (`cmd/webhook-receiver`)

A loopback-only development receiver for signed alert webhooks.

| Variable | Default | Meaning |
| --- | --- | --- |
| `KFLEET_RECEIVER_LISTEN_ADDR` | `127.0.0.1:9099` | Listen address. Must be a loopback host; the receiver exits otherwise. |
| `KFLEET_RECEIVER_SECRET` | required | HMAC secret used to verify `X-Kfleet-Signature`. |
| `KFLEET_RECEIVER_FAIL_FIRST` | `0` | Number of initial deliveries to fail before succeeding (failure injection). |
| `KFLEET_RECEIVER_FAIL_STATUS` | `503` | HTTP status returned by injected failures. Must be 400–599. |

The Helm charts set most of these through values (`registration.token`,
`auth.bootstrapAdmin`, `auth.sessionCookieInsecure`, `alerts.*`,
`timeline.retention`, `tenant.id`); see each chart's `values.yaml`. Secrets
can come from your own Kubernetes Secrets instead of chart-managed ones:
the hub chart supports `registration.existingSecret` (key
`registration-token`) and `auth.bootstrapAdmin.existingSecret` for bootstrap
credentials (keys `bootstrap-admin-username`, `bootstrap-admin-email`, and
`bootstrap-admin-password`), and the agent chart supports `hub.existingSecret` with `hub.existingSecretKey`
(default `hub-token`). For a hub behind a private CA, set the agent chart's
`hub.caBundle` to the PEM bundle, which becomes the agent's `KFLEET_HUB_CA`.

## Health and monitoring

### Hub

- `GET /healthz` — liveness. Always `200 ok` while the process serves HTTP.
  Use it for a Kubernetes liveness probe.
- `GET /readyz` — readiness. Answers `200 ready` only when the SQLite store
  answers a query within 2 seconds; otherwise `503` with
  `{"status":"unavailable","reason":"store unavailable"}`. Use it for the
  readiness probe so traffic drains while the database is wedged.
- `GET /metrics` — unauthenticated Prometheus scrape target (text exposition
  format 0.0.4). Serves aggregate gauges only; see
  [api.md — /metrics](api.md#metrics). Disable with `KFLEET_METRICS_ENABLED=false`.
- `GET /api/v1/meta` — public runtime metadata; verifies the hub is serving
  and reports the build version and demo mode.

Alert on:

- `readyz` failing (store unavailable — check disk space and I/O on the PVC)
- `healthz` failing (process down — the rollout should restart it)
- `kfleet_alerts_dead_letter` above zero on `/metrics` (webhook receiver failing)
- cluster `unreachable` alerts, which the hub raises after three missed
  heartbeat intervals, via the [alerts](alerts.md) webhook. An agent that
  cannot read its cluster's API server stops sending heartbeats, so the alert
  covers a lost API server as well as a lost agent
- repeated `401`s from agents in hub logs (rotated or wrong tokens)

### Agent

The agent serves `/healthz` and `/readyz` on `KFLEET_HEALTH_ADDR`
(`:8081` by default).

- `GET /healthz` — liveness. Always `200 ok` while the process can serve.
- `GET /readyz` — readiness, now honest about hub reachability. It answers
  `200 ok` only when the agent has completed a registration call with the
  hub **and** the last successful hub contact (registration, heartbeat, or
  status report) is within the staleness window: three times the agent's
  fixed 15-second heartbeat interval, so 45 seconds. Otherwise it answers
  `503` with `{"error":"no successful hub contact"}`. Registration counts as
  contact even while the agent is still pending approval; until that first
  registration succeeds, the agent reports not-ready.

This makes agent `/readyz` a usable fleet-connectivity signal: an agent cut
off from the hub goes unready within 45 seconds instead of reporting healthy
while it retries. Transient unready during registration backoff is expected;
persistent unready means the hub is unreachable, the token is wrong, or the
agent cannot read its cluster's API server. Watch agent logs for
`agent registration failed`, `agent heartbeat failed`, or
`failed to collect cluster state` to distinguish them.

## Upgrades

- **Pin chart versions.** Each `v*` release publishes matching OCI charts
  (`oci://ghcr.io/1solomonwakhungu/charts/kfleet-hub` and `.../kfleet-agent`)
  whose `appVersion` matches the release. Install with
  `helm upgrade --install ... --version X.Y.Z` so the chart and the images it
  deploys stay in lockstep.
- **Back up before upgrading.** The hub database holds users, sessions, the
  audit log, and the timeline. Take a consistent SQLite snapshot first; the
  procedure (including the WAL caveat and a one-off-pod recipe) is in
  [authentication.md — backup and restore](authentication.md#backup-and-restore).
- **Migrations run at boot.** On startup the hub applies additive SQLite
  migrations — creating tables such as `users`, `sessions`, `audit_events`,
  `alerts`, `operational_events`, and `settings`, plus indexes, triggers, and
  tenant/security-context columns — and seeds the two default alert rules.
  Existing cluster and agent records stay in place. There is no separate
  migration step to run; upgrade is a normal `helm upgrade` (or binary
  replacement) followed by a hub restart. After skipping versions, use
  `--reset-then-reuse-values` instead of `--reuse-values`, which leaves out
  settings that are new in the hub chart.
- **Roll back without a restore if you can.** The migrations only add to the
  database, so the previous version starts on the upgraded data. Restoring the
  backup also restores the agent tokens of that moment. An agent from 0.5.0 or
  earlier gets a new token whenever it misses a heartbeat. If that happened since
  the backup, the hub refuses it with `409`.
  Making the backup can already cause that, because it stops the hub. Remove
  each refused cluster in the hub and approve its agent again.
- **Agents from 0.1.x** cannot reconnect once the hub has been away for a
  heartbeat (15 seconds). Upgrade them together with the hub.
- **Re-register each agent when you upgrade it.** The agent keeps its token in
  memory, so the hub refuses the new pod with `409` as long as the cluster is
  still registered (see
  [Agent gets 409](#agent-gets-409-re-registering-cluster-already-registered-provide-the-current-agent-token-or-remove-the-cluster-first)).
  Stop the agent, remove the cluster in the hub, upgrade, then approve the agent
  on the Agents page:

  ```bash
  kubectl -n kfleet-system scale deploy/kfleet-agent --replicas=0
  # Remove the cluster on its page in the hub, or DELETE /api/v1/clusters/{id}.
  # Then run your usual helm upgrade --install command with the new --version.
  ```

  The cluster gets a new ID. Its earlier alerts and timeline entries stay under
  the old one. A restarted agent pod or node needs the same steps.
- **Upgrade hub and agent charts together** when the release changes the
  wire protocol (for example, log streaming), and re-check the agent's
  RBAC rules against the chart's current `values.yaml`.

## Uninstalling

`helm uninstall` of the hub also deletes its volume claim, and with it the
database: clusters, users, alerts, timeline, and audit log. To keep the claim,
set this annotation while the hub is still installed:

```bash
helm upgrade kfleet-hub oci://ghcr.io/1solomonwakhungu/charts/kfleet-hub \
  --version <installed version> --namespace kfleet-system --reset-then-reuse-values \
  --set 'persistence.annotations.helm\.sh/resource-policy=keep'
```

A new installation with the same release name and namespace then uses the old
database, with its old users and passwords.

## Troubleshooting

Each scenario: symptom → cause → fix.

### Agent registration returns 403 "agent registration is disabled on this hub"

The hub fails closed when no registration credential exists: no
`KFLEET_REGISTRATION_TOKEN` was set and no admin has ever rotated a token.
The hub logs a warning at startup naming the variable. **Fix:** set
`KFLEET_REGISTRATION_TOKEN` (or rotate a token in the UI at `/agents` /
`POST /api/v1/admin/registration-token/rotate`) and restart the hub, then
update the agent's `KFLEET_HUB_TOKEN`. See
[authentication.md — agent registration](authentication.md#agent-registration).

### Agent reports 401 "invalid registration token"

Registration is enabled but the presented token is wrong — usually the token
was rotated, so the previous static `KFLEET_REGISTRATION_TOKEN` is rejected,
or the agent's `KFLEET_HUB_TOKEN` does not match the hub. **Fix:** put the
current token in the agent's `KFLEET_HUB_TOKEN` (re-run the `helm upgrade`
with the new value) and restart the agent. Existing approved agents keep
their per-agent credentials and are unaffected.

### Agent gets 409 re-registering "cluster already registered; provide the current agent token or remove the cluster first"

Re-registration rotates the cluster's agent token, so the hub demands proof
the caller still holds the current credential (`existingAgentToken`). The
bundled agent carries its token in memory and re-registers fine, but a
restarted agent process has lost it and the hub never re-issues a stored
token. **Fix:** stop the agent, remove the cluster (operator or admin, from the
cluster detail page or `DELETE /api/v1/clusters/{id}`), then start the agent and
approve it. If an old agent pod is still running when you remove the cluster, as
during a rolling update, it can register first and the new pod stays refused:

```bash
kubectl -n kfleet-system scale deploy/kfleet-agent --replicas=0
# Remove the cluster in the hub, then:
kubectl -n kfleet-system scale deploy/kfleet-agent --replicas=1
```

This is the supported recovery path today; there is no agent-token reset
endpoint.

### Pod logs return 503 "no agent is connected for this cluster"

The browser-side SSE route only works when the cluster's approved agent has
its outbound WebSocket connected. The agent may be down, pending approval,
running a version without log streaming, or cut off by network policy.
**Fix:** check the agent pod is running and approved (`GET
/api/v1/agents/pending`), confirm the agent chart version supports log
streaming and grants `pods/log` RBAC (see
[pod-logs.md — RBAC](pod-logs.md#rbac)), then retry. The JSON error body is
deliberately not an event stream so the UI shows an explicit unavailable
state instead of reconnecting in a loop.

### Login or API call returns 403 "this action requires the admin role" (or operator)

The hub names the minimum role in every role-denied 403. This is expected RBAC
behavior, not a login failure — the session is valid but insufficient.
**Fix:** have an admin grant the needed role on the Users page
(`PATCH /api/v1/users/{id}`), or perform the action as an admin. The role
matrix is in [authentication.md — roles](authentication.md#roles). Browser
mutations that fail with "CSRF validation failed" are a different problem:
the client must send `X-Kfleet-CSRF: 1` (the embedded UI does this
automatically; custom scripts must too).
