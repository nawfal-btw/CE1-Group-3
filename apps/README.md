# Emergency Coordination API

For the verified native K3s deployment and fresh database setup, see
[`k8s/README.md`](../k8s/README.md). Kubernetes telemetry is documented there separately.

Start the local API, Keycloak, and PostgreSQL stack:

```sh
docker compose up --build
```

The services are available at:

- API: `http://localhost:4000`
- Keycloak: `http://localhost:8080` (`admin` / `admin`)
- PostgreSQL: `localhost:5432` (`emergency` / `emergency`)

The Keycloak realm and four matching demo accounts are imported from `keycloak/config`.
Configure their private password variables from `.env.example` before fresh initialization.

The existing Compose configuration applies migrations and demonstration data on startup.
The canonical seed ignores conflicts rather than overwriting existing operational records.
The verified K3s procedure runs initialization Jobs explicitly; preserve existing volumes.

## Tailscale vehicle authentication PoC

Native login, bearer validation, refresh/logout, Wails and existing manning rules
are retained. Vehicle requests additionally require a verified Tailscale node that
matches the resource's nullable unique `tailscale_node_id` association.

Apply migration `000004_bind_resource_terminal` after this branch's migrations1-3;
never apply this history to a salekin database. Existing deployments were not migrated.

Configure the API using the approved private ingress/LocalAPI topology:

```text
TAILSCALE_LOCALAPI_SOCKET=/localapi/tailscaled.sock
TAILSCALE_TRUSTED_PROXIES=<observed immediate proxy CIDR(s)>
TAILSCALE_INGRESS_HOST=<exact application HTTPS hostname>
```

Compose passes these optional values from its environment/.env. Also supply the
lookup socket mount and private HTTPS ingress; this patch starts no extra services.
Point the native API URL at that HTTPS origin. Restrict backend access to the trusted
proxy using private networking/NetworkPolicy; CIDRs alone are insufficient. Socket
access must permit WhoIs without daemon management. No loopback or caller identity
header is automatically trusted. The backend LocalAPI integration runs on Linux.

Missing/invalid configuration or failed lookup disables vehicle operations with503
while ordinary native authentication/reads remain available. Wrong terminal or forged
forwarding is denied. No passwords, tokens or LocalAPI response bodies are exposed.

An own-agency administrator sets the stable node ID in Resources. PATCH omission
preserves it; null clears it. An explicit association update clears manning so the
replacement terminal is usable. Blank or duplicate associations use the existing400 response.
The native Resource terminal screen discovers its vehicle through GET
`/api/v1/ops/resources/terminal`, then uses explicit Man terminal/End session actions.
PUT/DELETE manning and responder assignment transitions verify the originating node.
Original rules remain: accept/reject use manning, complete/cancel use the accepting
responder. Dispatcher cancellation needs no device lookup. Minimal resource locks
keep the mapping stable during writes; no new employee lifecycle or session policy.

Vehicle manning remains independent of native logout/expiry; neither automatically unmans vehicles.
This PoC adds no browser sessions, session-specific claims, ETA or crew functionality.
Live native-device acceptance requires deploying this branch behind verified ingress.

## Native application sessions

Apply migration `000005_application_sessions` only after this branch's migrations1-4.
The API now requires explicit `POST /api/v1/auth/session` following native login.
Keycloak-signed `sid` identifies the persistent application session across refreshes;
signed `auth_time` must be within five minutes for admission. Existing saved tokens
without an admitted application session require a new login once after upgrading.

Human pointer/keyboard activity signals `POST /api/v1/auth/activity` at most once per
minute. Ordinary reads, the minute-level profile check and token refresh do not count
as activity. After30minutes, `401 session_locked` hides the workspace. Unlock reuses
native PKCE login, then posts the old identifier to `/auth/unlock` with the fresh bearer.
It requires the same user, a new Keycloak session and authentication after locking;
the original12-hour application deadline is preserved. `/auth/logout` revokes the row
before native keyring clearing. API restarts preserve sessions. No tokens are stored
server-side; expired/revoked rows are deliberately retained to prevent readmission.

For a **fresh** Compose project, set a private `KEYCLOAK_DB_PASSWORD` (for example,
generate with `openssl rand -hex 32` and place it in an ignored local `.env`). Keycloak
uses `keycloak-postgres`, database/user `keycloak`, and volume `keycloak_data`, separate
from application PostgreSQL. Its database has no published port. This does not migrate
existing Keycloak data: preserve old projects/volumes and do not repoint them in place.

PoC boundaries: native instances sharing a Keycloak sid share application session
state; bearer replay and client-reported activity remain. Logout does not unman the
vehicle. Already admitted business requests may
finish during revocation. No tombstone cleanup, browser cookies, server-side refresh
credentials, session-specific vehicle claims or additional manning policies are added.

Unlock first terminates the current Keycloak SSO session using its refresh-token
logout endpoint, confirms HTTP204, then runs the existing native PKCE login. This
Keycloak-specific legacy endpoint was verified on26.3.3; recheck it on provider upgrades.
Other native instances sharing that sid lose refresh access; independent SSO sessions
are unaffected. The backend still requires a new sid and preserves the original deadline.
Provider failure or cancelled/failed login leaves the app locked. Successful provider
logout is remembered in memory so cancelled login can be retried without logging out
the already-ended session again. This retry marker does not survive process restart.
Ordinary logout revokes PostgreSQL first, ends the provider session, then clears the
keyring; provider failure returns an error without restoring application access.
Fresh login with retained native credentials also ends the old provider session,
allowing a new twelve-hour session after absolute expiry without extending the old row.

Rasmus's SSE incident notifications and observability exporters are retained. Streams
recheck application sessions before notifications and every15-second heartbeat; expired
access tokens close the stream so the native client can refresh and reconnect. Neither
SSE nor its reconnects update human activity. Lock/revocation ends native subscriptions.
Notifications remain process-local: cross-replica delivery is deferred to deployment work.
Compose observability config files referenced upstream are absent; completing those
files is deferred to Kubernetes/K3s integration, not required for API instrumentation.

Fresh installations: copy `.env.example` to an ignored `.env` and set all six private
credential values before startup. `db/seed.sql` now contains only demonstration
data; migrations create the schema. Keycloak imports four matching demo accounts
using the configured password variables. Existing databases/realms are not reset.
