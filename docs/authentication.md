# Hub authentication and authorization

kfleet authenticates human users with username and password credentials and
stores only bcrypt password hashes. A successful login creates a random,
server-side session whose raw token is held in an `HttpOnly`, `Secure`, and
`SameSite=Strict` cookie. Session tokens are stored in SQLite only as SHA-256
digests.

Health probes, static web assets, agent registration, agent heartbeats, and
agent snapshot reports do not use human sessions. Agent endpoints retain the
shared registration token and per-agent bearer token checks that existed before
human authentication was added.

## Bootstrap the first administrator

Set all three variables before the first hub start:

```bash
export KFLEET_BOOTSTRAP_ADMIN_USERNAME=admin
export KFLEET_BOOTSTRAP_ADMIN_EMAIL=admin@example.com
export KFLEET_BOOTSTRAP_ADMIN_PASSWORD='use-a-unique-password-of-12-or-more-characters'
```

The account is created only when the database contains no users. Later changes
to these variables do not overwrite accounts or passwords. Remove the password
from the runtime environment after the first successful start when your
deployment system supports that workflow.

The Helm chart exposes the same settings under `auth.bootstrapAdmin`. Protect
the values file with your normal secret-management controls. The chart defaults
to secure cookies and expects HTTPS:

```bash
helm upgrade --install kfleet-hub ./charts/kfleet-hub \
  --set registration.token="$KFLEET_REGISTRATION_TOKEN" \
  --set-string auth.bootstrapAdmin.username=admin \
  --set-string auth.bootstrapAdmin.email=admin@example.com \
  --set-string auth.bootstrapAdmin.password="$KFLEET_ADMIN_PASSWORD"
```

For local plain HTTP only, set `KFLEET_SESSION_COOKIE_INSECURE=true` or
`auth.sessionCookieInsecure=true`. Never use that setting on an internet-facing
hub.

## Roles

| Capability | read_only | operator | admin |
| --- | --- | --- | --- |
| View clusters, resources, timeline, policies, and live updates | Yes | Yes | Yes |
| Register or remove clusters | No | Yes | Yes |
| Approve pending agents | No | Yes | Yes |
| View alerts and alert rules | Yes | Yes | Yes |
| Acknowledge alerts | No | Yes | Yes |
| Create or edit alert rules | No | No | Yes |
| Change their own password | Yes | Yes | Yes |
| Create, update, disable, or delete users | No | No | Yes |
| Reset another user's password | No | No | Yes |
| Read the audit log | No | No | Yes |
| Rotate the agent registration token | No | No | Yes |

The store rejects changes that would leave the hub without an enabled admin.
Disabling or deleting a user takes effect on their next request, because every
request reloads the current user state. Open log streams and
`/ws/clusters` connections recheck the session every five seconds and close once
it has ended.

## Browser and API behavior

Login at `/login` or call `POST /api/v1/auth/login`. Browser mutations must
include `X-Kfleet-CSRF: 1`; the embedded UI sends it automatically. The custom
header and strict same-site cookie prevent cross-site form submissions from
performing authenticated mutations.

Authentication endpoints:

| Method | Path | Access |
| --- | --- | --- |
| `POST` | `/api/v1/auth/login` | Public |
| `POST` | `/api/v1/auth/logout` | Authenticated |
| `GET` | `/api/v1/auth/me` | Authenticated |
| `GET`, `POST` | `/api/v1/users` | Admin |
| `PATCH`, `DELETE` | `/api/v1/users/{id}` | Admin |
| `PATCH` | `/api/v1/users/{id}/password` | Self, or admin for other users |
| `GET` | `/api/v1/audit?limit=100` | Admin |
| `POST` | `/api/v1/admin/registration-token/rotate` | Admin |

`KFLEET_SESSION_DURATION` controls session lifetime and defaults to `24h`.

## Password changes and resets

`PATCH /api/v1/users/{id}/password` accepts `{"currentPassword": "...", "newPassword": "..."}` and returns `204`.
Every authenticated user may change their own password, and must supply their
current password, which is verified against the stored bcrypt hash before the
change is applied. Admins may reset any other user's password without the
current password; non-admins are rejected with `403`. The new password must be
12–72 bytes, the same rule enforced at user creation.

Changing or resetting a password invalidates **all** sessions for the target
account, including the session used for a self-change, so the user signs in
again with the new password. If an admin loses their password, another admin can
reset it. Create a second admin account early: a hub whose only admin password
is lost has no reset path, because changing the bootstrap variables does not
change an existing account. Every change is recorded in the
audit log as `user.password_update`; passwords themselves never appear in audit
records. The admin UI exposes resets on the Users page and displays the new
password exactly once, mirroring registration-token rotation. Changing your own
password is available through the API only.

## Admin web UI

The hub UI exposes every administrative capability above and gates each
affordance on the signed-in user's role, so operators and read-only users never
see actions the API would reject.

| Surface | Route | Required role |
| --- | --- | --- |
| Users: list accounts, invite a user, change roles, reset passwords, deactivate or delete | `/admin/users` | Admin |
| Audit log: filter by actor, action, target, and outcome | `/admin/audit` | Admin |
| Agent registration token rotation | `/agents` | Admin |
| Remove cluster | `/clusters/{id}` | Operator or admin |

The **Users** and **Audit log** entries appear in the sidebar only for admins;
users below that role who navigate directly to either route see an
"Admin access required" notice instead of an empty page or a raw 403.

Destructive actions — deleting a user, removing a cluster, and rotating the
registration token — require a confirmation dialog that states exactly what is
lost. The users page also disables deactivating or deleting your own account,
matching the hub's 409 responses for self-deletion and last-admin removal.
Rotated registration tokens are displayed exactly once, because the hub stores
only their hash.

The audit view requests the newest 100 events and widens the window in
100-event steps up to the hub's 1000-event maximum. Filtering by free text and
outcome happens over the loaded window.

## Audit log

Security-relevant events include first-admin bootstrap, successful and failed
logins, logout, user management, cluster registration and deletion, agent
approval, registration token rotation, CSRF rejection, and role denial. Audit
records never include passwords, raw session tokens, or registration tokens.

The `audit_events` table is append-only. SQLite triggers reject `UPDATE` and
`DELETE` statements, and the application store exposes only append and list
operations. Keep the database file on durable storage and include it in backup
and retention procedures.

### Backup and restore

SQLite keeps recent writes in a `-wal` sidecar file, so copying a live
`kfleet.db` can capture a torn snapshot. The distroless hub image has no
shell or `sqlite3`, so run SQLite's consistent-snapshot commands
(`.backup` or `VACUUM INTO`) from a one-off pod that mounts the PVC. These
commands assume a chart release named `kfleet-hub`:

```bash
kubectl -n kfleet-system scale deploy/kfleet-hub --replicas=0
kubectl -n kfleet-system wait --for=delete pod -l app.kubernetes.io/name=kfleet-hub --timeout=60s
kubectl -n kfleet-system run kfleet-db-backup --rm -it --restart=Never \
  --image=alpine:3.20 \
  --overrides '{"spec":{"containers":[{"name":"kfleet-db-backup","image":"alpine:3.20","command":["sh","-ec","apk add --no-cache sqlite >/dev/null && sqlite3 /data/kfleet.db \".backup /data/kfleet.db.bak\""],"volumeMounts":[{"name":"data","mountPath":"/data"}]}],"volumes":[{"name":"data","persistentVolumeClaim":{"claimName":"kfleet-hub"}}]}}'
kubectl -n kfleet-system scale deploy/kfleet-hub --replicas=1
```

A backup holds the same password hashes as the database, so keep it readable
only by its owner.

#### Restore

Stop the hub first. Then remove the `-wal` and `-shm` sidecar files **before**
copying the backup into place. After a crash they still hold writes from the
old database, and SQLite would replay them onto the restored file, which undoes
the restore or corrupts it. In the directory that holds `kfleet.db`:

```bash
rm -f kfleet.db-wal kfleet.db-shm
cp kfleet-backup.db kfleet.db
```

Start the hub again as the same user as before; that user must be able to write
`kfleet.db`. On Kubernetes, run the same steps from a one-off pod under the
hub's user ID:

```bash
kubectl -n kfleet-system scale deploy/kfleet-hub --replicas=0
kubectl -n kfleet-system wait --for=delete pod -l app.kubernetes.io/name=kfleet-hub --timeout=60s
kubectl -n kfleet-system run kfleet-db-restore --rm -it --restart=Never \
  --image=alpine:3.20 \
  --overrides '{"spec":{"securityContext":{"runAsUser":65532,"runAsGroup":65532,"fsGroup":65532},"containers":[{"name":"kfleet-db-restore","image":"alpine:3.20","command":["sh","-ec","test -s /data/kfleet.db.bak && rm -f /data/kfleet.db-wal /data/kfleet.db-shm && cp /data/kfleet.db.bak /data/kfleet.db"],"volumeMounts":[{"name":"data","mountPath":"/data"}]}],"volumes":[{"name":"data","persistentVolumeClaim":{"claimName":"kfleet-hub"}}]}}'
kubectl -n kfleet-system scale deploy/kfleet-hub --replicas=1
```

## Database migration

The hub applies additive SQLite migrations at startup. Existing databases gain
the `users`, `sessions`, `audit_events`, and `settings` tables, append-only audit
triggers, and lookup indexes. Existing cluster and agent records remain in
place. Back up the database before upgrading. Read
[Upgrades](operations.md#upgrades) before you roll back, because restoring the
backup can lock out agents. The hub runs SQLite in WAL journal mode, so the database directory also contains
`-wal` and `-shm` sidecar files; back up with `sqlite3 kfleet.db ".backup
'kfleet-backup.db'"` or while the hub is stopped, because copying the bare
file can miss committed writes.

## Agent registration

`POST /api/v1/agents/register` fails closed: when neither a rotated
registration token nor the static `KFLEET_REGISTRATION_TOKEN` is configured,
the hub returns `403` with "agent registration is disabled on this hub" and
logs a warning at startup (`set KFLEET_REGISTRATION_TOKEN to enable it`) while
continuing to serve every other capability. Set `KFLEET_REGISTRATION_TOKEN`
(or rotate a token as below) before agents can register.

Registering a cluster name that already exists re-registers that cluster and
rotates its agent token. The request must prove the caller still holds the
current agent credential by sending it as `existingAgentToken`; a missing or
wrong value is rejected with `409` ("cluster already registered; provide the
current agent token or remove the cluster first"). A correct value proceeds
with the normal rotation.

The bundled agent keeps its registration-issued token in memory for the
lifetime of the process, so the re-registrations it makes while running —
retrying while pending approval, and re-registering once an operator approves
it — carry that token and rotate normally without operator action. An agent
process that restarts loses that in-memory token and the hub never hands out
a stored token again, so its re-registration receives `409` until an admin
removes the cluster and lets the agent register fresh. There is no
operator-facing agent-token reset endpoint today; removing and re-registering
the cluster is the supported recovery. Third-party agents that re-register a
still-registered cluster name need the same current-token proof or the same
admin recovery.

## Agent registration token rotation

`POST /api/v1/admin/registration-token/rotate` returns a new raw registration
token once and persists only its hash. After the first rotation, the previous
static `KFLEET_REGISTRATION_TOKEN` is rejected. Existing approved agents keep
their per-agent credentials and continue reporting normally.
