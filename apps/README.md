# Emergency Coordination API

The API uses Keycloak for signed access-token authentication. Application PostgreSQL
owns operational roles, agencies, coalitions and active-account eligibility. Keycloak
and the application have **separate PostgreSQL instances, credentials and volumes**.
Operational requests use only the passkey browser BFF and PostgreSQL sessions. Shared JWT validation remains for OIDC and future native support.
Browser logout revokes locally before navigating to Keycloak for SSO termination.
Terminal binding is implemented; final Kubernetes rollout remains pending.

## Temporary Docker Compose development

This is the team's temporary browser-first development environment, not a separate
application or the final deployment. It uses the same BFF, PostgreSQL schema,
authorization and genuine Tailscale vehicle checks. Kubernetes retains Operator
ingress and independent LocalAPI lookup; its manifests are unchanged.

Prerequisites: Docker with Linux containers, recent Compose supporting `!reset` and
`!override`, Tailscale on browser/vehicle devices, MagicDNS/HTTPS enabled, a passkey
provider and one-time tailnet administrator assistance. No PowerShell, Go, Node,
Kubernetes, NGINX or custom setup script is required on the host.

### First-time configuration (fresh clone only)

From the repository root, `cd apps`. On Linux/macOS:

```sh
umask 077
cp .env.example .env
chmod 600 .env
```

On Windows, copy the template to `apps/.env` in your editor and restrict its file
permissions to your user, SYSTEM and Administrators. Never overwrite an existing
environment file. `.env` is ignored by Git and excluded from the image build.

Edit every `REPLACE` value. Choose a NEW `COMPOSE_PROJECT_NAME`, two unused lowercase
`APP_TS_HOSTNAME`/`KEYCLOAK_TS_HOSTNAME` names (check Machines AND Services), and your
actual `TAILNET_DOMAIN`, such as `tail123456.ts.net`. Origins/RP are derived from these.
Do not reuse another developer's names or credentials.

The template selects both existing files automatically:

```dotenv
COMPOSE_PATH_SEPARATOR=,
COMPOSE_FILE=compose.yaml,compose.tailscale.yaml
```

The explicit separator works on Windows, Linux and macOS: no repeated `-f` arguments.
Keep default client IDs and database names unless deliberately configuring otherwise.
Use different random values for ALL ten password/client-secret placeholders. A password
manager can generate them, or run this command separately for each value:

```sh
docker run --rm node:24.11.1-bookworm-slim node -p "require('node:crypto').randomBytes(32).toString('hex')"
```

For `BROWSER_TOKEN_ENCRYPTION_KEY`, generate an independent base64-encoded 32-byte key:

```sh
docker run --rm node:24.11.1-bookworm-slim node -p "require('node:crypto').randomBytes(32).toString('base64')"
```

Paste values privately into `.env`; never share terminal output or commit that file.
Back up its credentials/encryption key and keep them stable across rebuilds. Confirm
`docker compose ls -a` shows no conflicting project before creating a fresh environment.

### One-time tailnet policy and registration

The administrator merges these reusable development tags/grants into existing policy:

```json
"tagOwners": {
  "tag:ce1-compose-app": ["autogroup:admin"],
  "tag:ce1-compose-idp": ["autogroup:admin"]
},
"grants": [
  {"src":["autogroup:member"],"dst":["tag:ce1-compose-app","tag:ce1-compose-idp"],"ip":["tcp:443"]},
  {"src":["tag:ce1-compose-app"],"dst":["tag:ce1-compose-idp"],"ip":["tcp:443"]}
]
```

This permits ALL tailnet members to reach development HTTPS, but grants no application
account or console authority. Admit intended teammates to the tailnet; no per-teammate
policy edits are needed. Ordinary user-owned laptops need no vehicle tag: PostgreSQL
matches their actual stable node IDs. For tagged terminals, explicitly add their
approved vehicle tag to the first grant's sources. Preserve unrelated policy entries;
do not add allow-all grants, Funnel, SSH or route access.

```sh
docker compose config --quiet
docker compose up -d --no-deps app-tailscale keycloak-tailscale
docker compose exec app-tailscale tailscale --socket=/localapi/tailscaled.sock login
docker compose exec keycloak-tailscale tailscale login
```

Complete both private registration links. The administrator assigns
`tag:ce1-compose-app` to the new application node and `tag:ce1-compose-idp` to the new
Keycloak node. All teammates reuse these tags but choose unique node names. Verify
actual DNS names match the derived origins BEFORE enrollment. Keep names/RP stable;
changing them can require new passkeys. Do not copy another node's state or auth keys.

### Initialize databases and enroll (new empty databases only)

```sh
docker compose up -d --wait postgres keycloak-postgres
docker compose run --rm --no-deps migrate
docker compose run --rm --no-deps seed
docker compose up -d
docker compose ps
```

Migrations 1–6 target only application PostgreSQL; Keycloak owns a separate database.
Seed runs transactionally but MUST NOT be rerun over populated business records.
Migration/seed services use the init profile and do not run during ordinary startup.
Keycloak imports `keycloak/config/emergency-realm.json` into a fresh realm; existing
realms are skipped, not updated by import. Wait for healthy Keycloak/API availability.

Open the application HTTPS origin. Choose **Set up your passkey**, use `siteadmin`
and `DEV_SITEADMIN_PASSWORD` privately from `.env`, complete registration, return,
then **Sign in with passkey**. Fresh seed accounts already have administrator-authorized
registration actions. Repeat for `dispatcher`, `calltaker`, `responder` using their
respective DEV passwords. Enrollment itself creates no operational session; ordinary
login/unlock remain passkey-only. No Keycloak admin-console bootstrap action is needed.

SQL and Keycloak seeds link four matching UUIDs. Siteadmin belongs to Fire Aalborg;
the seeded responder belongs to EMS. Other SQL fixture users do not have Keycloak
accounts. Siteadmin can provision own-agency dispatcher/responder employees in Employees;
share their enrollment credentials privately and use a separate employee browser profile.
For a clean vehicle test, create a Fire responder and Fire resource; the seeded
dispatcher can request it for its own open apartment-smoke incident. Agencies and
coalitions are seeded; no global agency-bootstrap UI is provided.

### Everyday development (from apps)

```sh
docker compose up -d
docker compose up -d --build
docker compose stop
```

For Go OR Svelte edits, rebuild and refresh the browser. The image includes compiled
Svelte assets and caches unchanged stages; no Vite hot reload is configured.
To rebuild only the application: `docker compose up -d --no-deps --build api`.
When adding migration files, explicitly run the migrate command above against the
intended database. Do not enable the init profile globally or rerun seed for a restart.
Never use `down -v`, delete state volumes, regenerate credentials or re-register healthy
nodes. Existing environments must retain the SAME project name, secrets and node state.
If transitioning from an older setup, preserve its values in the private `.env`, add
the two COMPOSE selection settings, and do NOT repeat registration/seeding/enrollment.

### Vehicle checks, trust boundary and troubleshooting

Run `tailscale status --json` on the intended laptop and copy `Self.ID` to the
own-agency resource's **Terminal stable node ID**. The responder signs in from that
device, discovers the terminal and explicitly claims it. Dispatcher allocates;
responder accepts/rejects in Requested, then opens Accepted incident details and edits
eligible same-agency crew/completes assignments. Lock suspends authority; unlock requires
explicit reclaim. Logout terminates session authority without cancelling assignments.
A different originating node cannot control that resource. Two browser profiles on
one laptop are NOT two device identities.

API and Serve share a private network namespace: API binds only 127.0.0.1:4000, trusts
explicit 127.0.0.1/32 and has no published port. Nonroot API uses the same daemon's Unix
WhoIs socket, not client-supplied node IDs; daemon state is not mounted into API.
Read-only socket mounting alone does not establish LocalAPI authorization. Outbound
Keycloak HTTPS uses the node's private CONNECT proxy with certificate verification.
Docker/host administrators and members of that namespace are trusted. Never publish
the backend/socket or broaden proxy trust. Kubernetes keeps its separate protected
Operator/NetworkPolicy ingress boundary; no loopback is automatically trusted.

For issuer/connectivity errors check DNS, tags/grants, exact HTTPS issuer and credentials;
never disable TLS verification. Terminal503 means lookup unavailable; ordinary reads
remain usable for lookup-only failures, but loss of Serve itself removes HTTPS access.
Terminal404/403: check exact association, agency, eligibility and explicit console claim.
Use `docker compose ps` and private diagnostics; don't share cookies, callbacks or logs
containing credentials. Enrollment return alone isn't proof of registration; the
previously documented return-notice limitation remains.

Verified in the isolated Compose environment: fresh admin/responder enrollment/login,
real terminal claim, reject/accept/complete, crew changes, controlled lock/unlock/reclaim,
rebuild persistence, wrong-real-node association denial, lookup-only failure isolation
and complete logout. Another teammate machine and independent second-physical-device
network denial are untested; final Kubernetes deployment acceptance remains separate.
Future business endpoints reuse existing trusted device evidence and transactional
console guards, without deployment-specific authorization shortcuts.

## Browser-first application integration

The current project targets a browser-based Svelte application for all four roles,
including vehicle responders. `desktop/frontend` reuses Rasmus's Svelte screens with
one same-origin `/api/v1` request helper. The API image builds the frontend from its
lockfile and serves the landing page and compiled assets at the application HTTPS
origin. The authored Wails Go source is retained for possible
future use, but its native authentication is not enabled in the secured backend.
Older React/Fyne sources are recoverable from the preservation branch.

Upstream source was selectively imported from Rasmus commit
`c79ee537dc8a3530f5f521742e4c815648523233`, excluding `node_modules`, generated
bindings and build artifacts. Install frontend dependencies with `npm ci` in
`desktop/frontend`, then run `npm run build`; generated files remain ignored.
No root Go workspace is introduced: the native module stays separate from API builds.

The API serves `/` and `/assets/{asset}` from `/app/frontend` in the distroless image.
Local API execution requires the same `frontend` directory relative to its working
directory. Static routes are public only at the configured secure origin; they do not
replace protected API routes or authentication errors. No SPA fallback is installed.
The landing page bootstraps `GET /api/v1/me`; login and complete logout submit top-level
same-origin POST forms. The OIDC callback returns to the fixed application root.
Access, refresh and ID tokens are never exposed to JavaScript or stored in browser storage.

Trusted keyboard, pointer and touch interactions signal `/auth/activity` at most once
per minute while authenticated and visible. There is no periodic activity timer.
A separate one-minute read-only profile check detects server-side locking without
extending activity. Hidden tabs conceal operational content and recheck when visible.
Lock detection on an unattended visible tab can lag by up to one check interval;
the backend still denies expired/locked requests immediately.

Locking clears protected view data and aborts outstanding requests. A request generation
guard prevents delayed responses from restoring an old session. Locked sessions offer
top-level passkey unlock and complete logout. All identity, timestamp, rotation and
absolute-expiry checks remain server-side. Temporary provider/network failures retain
the session, with protected content concealed when a session check cannot complete.
No frontend tokens, renewal mechanism, local inactivity policy or mutation retry exists.
Responder vehicle/crew mutations require verified terminal identity and an explicit current console claim.

Site administrators use the existing Employees view for own-agency dispatcher/responder
provisioning. Required fields are first name, last name, username, email and role; the
backend supplies agency and strong password. Creation and explicit password reset show
the authorized response in a transient disclosure, never employee caches, storage,
URLs or logs. Dismissal, navigation, page hiding, locking and logout clear it. This is
application-level clearing, not a claim to erase browser memory or DevTools history.
Administrators must verify identity and communicate credentials securely. A lost
disclosure cannot be retrieved by ordinary reads; use an explicit authorized reset.

Employees use the common application root and **Set up your passkey**, a top-level POST
to `/auth/enroll`. Use a separate employee browser profile, not the administrator's
session. The restricted enrollment client requires username/password and administrator
authorization; Keycloak handles passkey registration. Return to EMS is not proof of
registration and does not create an operational session. Normal passkey login follows.

Employee details expose passkey metadata, pending registration, authorize/cancel,
selective revocation, full recovery, explicit password reset, archive and restore.
Security-sensitive changes require confirmation and revoke browser sessions as documented.
Recovery retains the password; selective revocation preserves other passkeys. Restore
does not recreate revoked credentials or sessions. The existing DTO does not expose
username or archival status on reads: reset disclosure uses the employee's existing
username, and lifecycle actions remain backend-validated rather than inventing UI state.
Management mutations are never retried automatically. On an uncertain failure, refresh
records before deciding to retry; failed recovery can leave admission blocked until an
authorized retry completes it. Operational bearer admission is disabled; live client grant disablement remains pending.

The active realm seed is `keycloak/config/emergency-realm.json`. Its content preserves
our verified security configuration rather than adopting the upstream native-client
settings. The duplicate compatibility seed was removed; import only the canonical seed. Seed files do not update
an existing realm automatically. No Keycloak restart or reimport is needed here.

`proximateLandmarks` is removed from incident requests, responses and application
models. The nullable legacy database column remains unused to preserve migration
history and existing data; no new migration is needed. Verified Tailscale terminal identity and PostgreSQL session claims now guard browser vehicle mutations.

## Historical fixture reference (not the teammate quick start)

The following section records the pre-existing developer fixture and its ignored paths.
Do not run its commands on a new clone. Use Temporary Docker Compose development above.

Use a new explicit Compose project and a protected, locally ignored environment file
populated from `.env.example`. Replace every `REPLACE` value. Generate distinct random
URL-safe secrets (for example 48 hexadecimal characters); do not reuse seed passwords.
Never commit the populated file, resolved Compose output, tokens or generated Secrets.
Existing committed development defaults in legacy files require team coordination;
they have not been rotated or established as safe.

The current isolated fixture uses distinct assigned Tailscale hostnames:

- API: `https://chub.tail0d586b.ts.net`
- Keycloak: `https://ce1-keycloak.tail0d586b.ts.net`
- Exact issuer: `https://ce1-keycloak.tail0d586b.ts.net/realms/emergency`
- Exact WebAuthn RP ID: `ce1-keycloak.tail0d586b.ts.net`

Windows Serve forwards application HTTPS443 to `127.0.0.1:24010`. The opt-in
`compose.tailscale.yaml` adds one dedicated userspace Tailscale node for Keycloak.
It serves HTTPS443 to `http://keycloak:8080` over a private Docker bridge. Keycloak
has no published host port, and the old Windows8443 handler has been removed. No
NGINX, Funnel, subnet routing, exit node or public exposure is configured. Certificates
are managed by Tailscale; certificate-transparency records disclose the hostnames.
Tailscale connectivity does not replace application authentication or authorization.

From the repository root, normal startup of the already initialized fixture is:

```powershell
$tsComposeArgs = @('-p','ce1-r4-review','--env-file','infra/auth/local/r4/runtime.env',
  '-f','apps/compose.yaml','-f','apps/compose.tailscale.yaml')
docker compose @tsComposeArgs config --quiet
docker compose @tsComposeArgs up -d --no-deps --pull never keycloak-tailscale keycloak api
```

The databases must already be running. For a separately approved fresh project, full
Compose startup also initializes the databases, migrations and demonstration seed.
Do not rerun development seeding over existing business records. Always use the same
explicit project and persistent volumes for an existing deployment.

For initial node registration only, set `KEYCLOAK_TS_HOSTNAME` to an approved unused
name and run `tailscale login` inside the new container. Complete registration
interactively; no auth key is required. Verify its actual DNSName and CertDomains before
setting Keycloak's public origin/RP. Never blindly reuse this machine's hostname or
copy its state to another node. Keep `/var/lib/tailscale` in its named Docker volume;
`TS_AUTH_ONCE=true` preserves registration across normal restarts. Do not re-run login
on a healthy tagged server. No TUN device, privileged mode or NET_ADMIN is required.
The read-only Serve directory uses native `${TS_CERT_DOMAIN}` substitution.

The administrator-applied policy tags only the dedicated node `tag:ce1-keycloak`,
preserves member-to-member connectivity, permits members to that tag only on TCP443,
and grants no initiated peer connections from it. Replies work normally. Policy and
tag changes require administrator approval; the policy copy/state/registration links
stay local and ignored. Tailscale SSH and route acceptance are disabled on this node.
The node joins only `keycloak-ingress`; it receives neither database credentials nor
either database network. Keycloak joins that bridge and its own database network;
the API uses its application network and outbound HTTPS to the external issuer.

For another machine, configure its actual distinct HTTPS origins and RP hostname.
HTTPS/MagicDNS and suitable private access permissions must already be enabled. Stop
if DNS, certificate trust or permissions fail; never use an HTTP issuer or disable TLS
verification. The final Kubernetes design uses separate Operator ingress endpoints,
not this opt-in local container topology. Any future hostname handoff must preserve
the RP hostname or coordinate fresh passkey enrollment without deleting credentials.

Compose starts both healthy databases, runs the existing application migration job,
then the development seed job, and starts Keycloak/API. Only application jobs join the
application database network; only Keycloak joins its database network. Neither database
publishes a host port. The two database networks are internal; separate private
service/ingress bridges allow the required outbound traffic. Credentials are environment-supplied; the realm seed uses native
Keycloak environment placeholders. Startup import **skips an existing realm**: editing
the seed does not update a populated realm or replace a backup.

Keycloak uses `start --import-realm`, a fixed full external HTTPS hostname,
`KC_PROXY_HEADERS=xforwarded`, and private backend HTTP. Health uses management port9000
inside the container; this port is neither published nor routed by Serve. The admin
console/API remain authenticated endpoints on the private Keycloak origin. The API
uses its image entrypoint and port4000. `KEYCLOAK_CLIENT_ID=emergency-api` is required
alongside issuer, JWKS URL and audience; administration uses `emergency-api-admin`.

The trusted proxy boundary is the loopback binding/private container network and the
trusted development host. Serve overwrites forwarded host/protocol/client address;
Keycloak's fixed hostname pins external URLs. Current-host probes confirmed that spoofed
forwarded host, protocol, port and standard Forwarded values do not change discovery
or authorization redirect origins. Do not expose backend ports on other interfaces.
The API accepts browser HTTPS directly or from `BROWSER_TRUSTED_PROXIES` only: exact
source CIDRs for the verified final proxy hop, exact public Host and exactly one
`X-Forwarded-Proto: https`. Serve must overwrite forwarding headers. Forwarded-For
and forwarded host are never authentication trust inputs. Do not copy a broad Docker
or tailnet subnet into this allowlist; verify the actual hop for each deployment.

Internal proxy-to-service HTTP and database connections are plaintext within the
restricted MVP boundary. This does not protect against a compromised host/container
or privileged infrastructure operator; revisit transport encryption when that boundary
changes. Compose's database users own only their dedicated instances; runtime/migration
privilege separation is a future hardening item, not an implemented guarantee.

## Verification and limitations

The isolated R.5B.1 fixture verified separate trusted HTTPS hostnames, exact issuer,
API-container TLS/database separation, native Keycloak cookies, restricted peer
access and restart persistence. New-RP passkey enrollment and the browser-client
flow succeeded interactively; the preserved old-RP credentials were not modified.

R.5B.2 adds the actual BFF. Signed-token/HTTP tests and isolated PostgreSQL tests
cover callback binding/replay, expiry, atomic replacement/rollback and revocation.
Live fixture checks cover all four PostgreSQL roles, current role/agency changes,
archived-account denial, CSRF, browser vehicle restrictions, API restart persistence,
logout/replay, all seven assigned endpoints and existing bearer/business workflows.
Interactive WebAuthn BFF login, the authenticated dispatcher profile, hashed-session
persistence, profile access after API restart and actual application-cookie absence
on Keycloak requests were verified. A focused logout retry confirmed an active
session was deleted, followed by profile401. The first longer attempt had expired
before logout and was correctly treated as inconclusive for revocation.
R.5C.1 also verified two real automatic renewals over more than eleven minutes,
including renewal after an API restart, with the original session/deadline unchanged.
Two independent backend test instances verified PostgreSQL renewal serialization
and logout concurrency.
Kubernetes remains offline-rendered only. Archived-account operational denial is403;
invalid authentication is401; browser authentication-store outages are503.

## Browser authentication foundation (R.5A)

`emergency-browser` is separate from the unchanged operational `emergency-api` client.
It is confidential, code-flow only, with mandatory PKCE S256 and exact callback
`APP_PUBLIC_ORIGIN/auth/callback`. There are no wildcard callbacks or web origins;
a server-side BFF does not require CORS. Post-logout redirect is exactly the application
root. Password, implicit, service-account, device, CIBA and token-exchange grants are
disabled. Tokens carry the API audience and subject, not operational roles/groups.
The existing bearer validator still accepts only its configured operational client;
The BFF validates browser tokens in a separate code-flow profile; it does not broaden
the operational bearer authorized-client allowlist.

Supply a separate `KEYCLOAK_BROWSER_CLIENT_SECRET` and `KEYCLOAK_WEBAUTHN_RP_ID`
(the Keycloak DNS hostname, without scheme or port) alongside the existing environment
values. The seed includes a client-specific required username -> passwordless WebAuthn
flow, with user verification required and no Cookie/password/alternative execution.
The default realm browser flow and existing operational/provisioning clients remain
unchanged. Use supported Admin REST operations for an initialized realm: startup import
will not apply these changes to it. Do not reset the realm to synchronize the seed.

The isolated R.4 realm was updated and verified through Admin REST. A new synthetic
account enrolled a passkey under supervision and authenticated interactively through
the browser client. Its bootstrap password credential was then removed (before that
browser-client test). The initial R.5A callback rejection predated BFF implementation. R.5B.2 mounts the
real callback and sessions; do not interpret the earlier R.5A test as browser-session
verification. No original user, passkey, realm signing key or persistent environment
was replaced. Do not add test users or private enrollment material to the seed.

Approved future policy: all four PostgreSQL operational roles may use browser login;
access tokens last five minutes, application sessions at most twelve hours, server-side
renewal, thirty-minute human-inactivity lock with WebAuthn unlock, local revocation
before Keycloak logout. Client access lifespan300, idle1800 and maximum43200 are set.
The realm SSO parent maximum was increased from36000 to43200 because it caps client
sessions; idle1800 and unrelated lifetimes remain unchanged. Refresh tokens are enabled
for this client; realm refresh-token reuse revocation remains unchanged (disabled).
R.5C.1 implements on-demand renewal and PostgreSQL coordination. Current refresh-token
reuse policy is documented below; R.5C.2 adds persisted human-inactivity locking and same-user WebAuthn unlock.
Polling must not be treated as human activity.

Employee enrollment is administrator-supervised after identity verification. Strong
generated passwords remain in Keycloak; normal browser login and unlocking use only
passkeys. Administrator-assigned required actions authorize additional/replacement
passkeys. Password deletion, automatic expiry, single-use bootstrap and manual enrollment
completion are not required. R.5D.2 implements the backend contracts below; physical
verification of this integrated phase is recorded separately in the local handoff.

Current application and Keycloak cookies have separate hostnames. Use Secure, HttpOnly,
host-only application cookies without a broad Domain attribute. Different ports alone
never isolate cookies. Exact Origin checks protect cookie-authenticated mutations;
actual BFF browser-cookie isolation was also confirmed manually in browser Network.
Existing old-RP credentials are retained, but cannot simply be reassigned to the new RP.

Browser responder admission must not grant vehicle-bound mutations. R.5B.2 enforces an
explicit browser-credential restriction within the current authorization architecture;
Verified responder/vehicle/terminal console binding now replaces that restriction.
Existing bearer vehicle operations still lack that future device boundary and are
not ready for unrestricted operational deployment.

## Browser BFF (R.5B.2)

- `POST /auth/login`: exact HTTPS application Host and Origin; five-minute hashed
  state/browser/nonce transaction; confidential code exchange with PKCE S256.
- `GET /auth/callback`: strict unique parameters, atomic browser-bound consumption,
  shared JWKS signature/issuer verification, separate ID/access audience/type/client
  checks, nonce and matching UUID subject. No caller-selected redirects. Success
  redirects to the existing `GET /api/v1/me` profile until frontend integration.
- `GET /api/v1/me`: the existing profile contract, authenticated by cookie or the
  existing bearer mechanism. No duplicate `/auth/me`. Responses are `no-store`.
- `POST /auth/logout`: exact HTTPS Host/Origin; delete the presented application
  session before clearing its cookie. Idempotent; database failure returns503 and
  preserves the cookie. Pending login cookies are unaffected. Success returns303 to
  validated client-ID Keycloak logout; SSO termination requires completion there.

`auth.login_transactions` and `auth.sessions` are added by forward migration000002.
Both reuse the application's existing GORM SQL pool, never Keycloak's database.
Only hashed opaque session identifiers and direct `users.id` linkage are stored;
PostgreSQL role, agency and eligibility are resolved on every protected request.
No role/group/agency snapshots, identity mapping table or automatic user creation.
Replacement inserts/deletes within one READ COMMITTED transaction. Missing previous
sessions are acceptable; concurrent successful logins can create distinct sessions.
A lost COMMIT acknowledgement is uncertain: no cookie is issued and no automatic
retry is attempted; it does not prove that the old session survived.

Session cookies are `__Host-ce1-session`, Secure, HttpOnly, SameSite=Lax, Path=/,
without Domain; the five-minute binding cookie is `__Host-ce1-login`. A new random
session replaces the old one only after commit. Malformed/duplicate cookies and
mixed cookie+Authorization requests are rejected without credential fallback.
Cookie mutations require exactly one matching Origin; operational bearer requests are rejected.
Authentication responses are no-store/no-referrer; no token material reaches JS.

The absolute session ceiling is twelve hours. R.5C.1 renews tokens server-side on
requests when roughly thirty seconds remain, or when a later request needs renewal.
Active usage requires no five-minute login redirect or browser token management.
The cookie lasts until the original absolute deadline; renewal never extends it.
Access and ID tokens are transient. `refresh_credentials` stores an AES-256-GCM
encrypted refresh credential and original validation metadata; ciphertext is bound to
the session, user and configured issuer/client. PostgreSQL roles/agencies remain current.

Only renewal takes a session-row lock, with a five-second operation deadline. Waiting
API instances re-read refreshed state; logout uses the same database serialization
and renewal cannot recreate a deleted session. Invalid refresh grants revoke locally;
transient failures preserve the row, allowing only an existing unexpired proof or503.
No automatic retry follows an uncertain refresh/commit outcome. Keycloak currently
has refresh-token revocation disabled: replacement tokens are saved, but one-use
rotation is not enforced. Changing that setting needs a reviewed ambiguity policy.

Set `BROWSER_TOKEN_ENCRYPTION_KEY` to base64-encoded independent random32bytes in
protected configuration, identical across replicas/restarts. Never generate a new key
on startup. The Kubernetes `browser-sessions` Secret supplies it to the API only.
Key replacement/loss requires coordinated reauthentication; no automatic key rotation.
Forward migration000003 adds only the encrypted column. Existing sessions lacking
credentials require one fresh login; migrations000001/000002 remain unchanged.

R.5C.2 enforces thirty-minute inactivity separately from token renewal, as below.
R.5C.3 adds RP-initiated Keycloak logout. Without requests, Keycloak online refresh
credentials can expire at its thirty-minute idle
limit and require fresh authentication. No offline tokens or background worker are used.
Expired records cannot authorize before eventual cleanup; no cleanup worker is added.

Set `APP_PUBLIC_ORIGIN`, `KEYCLOAK_BROWSER_CLIENT_ID=emergency-browser`, its independent
`KEYCLOAK_BROWSER_CLIENT_SECRET`, the encryption key above, and narrowly verified `BROWSER_TRUSTED_PROXIES`.
Keep secrets in the existing protected environment file/Secrets, never CLI flags.
For an initialized fixture, run its existing migration job against the verified
application database before rebuilding **only** the API; do not rerun seeding.
Do not apply the down migration while sessions are in use: it drops only auth tables.

Browser responders retain existing read visibility but cannot man/unman vehicles,
accept/reject/complete/cancel assignments or mutate crew. Dispatcher cancellation
remains permitted by existing business rules. Legacy bearer vehicle actions remain
an inactive native foundation; browser console authorization now requires device/session binding.

## Activity and WebAuthn unlock (R.5C.2)

Migration000004 backfills `last_activity_at_utc` from session creation and adds a
nullable unlock-session binding to the existing one-time login transactions. Applied
migrations remain unchanged. No lock flag, worker, extra role snapshot or new setting.
At thirty minutes since recorded human activity, cookie-authenticated operations
return401 with `{"error":"session_locked"}`. The row/cookie remain available for unlock.
Ordinary reads, dashboard polling and automatic renewal never update human activity;
locked sessions cannot renew or be revived by late activity signals.

`POST /auth/activity` uses the existing cookie and exact HTTPS Host/Origin checks,
rejects ambiguous credentials and checks current PostgreSQL eligibility. It returns204
and records server time at most once per minute; repeated signals are coalesced without
row updates. Activity never moves the absolute expiry. A conservative older activity
time is safe and supported for isolated boundary tests; clients cannot supply timestamps.

`POST /auth/unlock` requires the existing locked, absolute-unexpired session. It reuses
state/nonce/browser binding/S256 and the required fresh WebAuthn flow. The callback
requires the same UUID and current PG eligibility, then locks/rechecks the original
row and atomically inserts a fresh opaque identifier/encrypted credentials and deletes
the old row. Original creation and twelve-hour expiry are preserved. Missing/revoked/
expired targets fail closed; deletion also removes pending unlock bindings. Normal
login remains a separate fresh-login/account-switching operation.

R.6 frontend contract: send empty same-origin POST `/auth/activity` only for actual
keyboard/pointer/touch interaction, throttled to roughly once per minute. Do not send
it from dashboard polls or token-renewal timers. No frontend activity code is added
here. Coalescing may conservatively lock slightly early relative to the final physical
interaction; it is not proof of human presence against malicious same-origin JS.
On `session_locked`, stop protected operations and offer a top-level same-origin POST
form to `/auth/unlock`; preserve the HttpOnly cookie. Do not substitute ordinary login
for unlocking or automatically replay mutations. Ordinary401 requires fresh login;
absolute-expired sessions cannot unlock. Existing `/api/v1/me` remains the sole profile.
Logout works while active or locked. R.5C.3 deletes the application session and clears
its cookie before returning303 to the validated Keycloak end-session endpoint.
R.6 must submit a top-level same-origin POST form to `/auth/logout`, rather than
fetch-following the cross-origin redirect. Keycloak may require confirmation.
The fixed client-ID logout uses the registered application-root return URI, with no
ID-token hint. Abandoning confirmation or a Keycloak outage leaves local access revoked,
but provider SSO termination remains unconfirmed. Database failure returns503 without
cookie clearing or redirect. No front-channel/back-channel infrastructure is added.

Isolated verification used an aged activity timestamp instead of waiting thirty minutes;
the real browser then rejected profile/late activity, required a fresh same-user passkey,
and rotated the session without changing creation or absolute expiry. A controlled
proof-expiry trigger verified real renewal after unlock without recording activity.
Different-user, expired/revoked target and concurrency failures are automated tests.

## Kubernetes alignment (templates, not a deployed environment)

The existing manifests now use API port4000 and the image entrypoint without a shell.
Independent PostgreSQL controllers/claims and ClusterIP services isolate the databases.
The pinned Keycloak image uses the same realm import and private management probes.
`app-migrate` runs once before API replicas; API TCP probes establish listener readiness
only, not full database/Keycloak health. Choose an appropriate API image/tag per cluster.

No cluster context or operator installation was available during R.4. Offline YAML
rendering is not API-server schema validation or a runtime test. Before deployment,
coordinate a fresh namespace, storage class, image availability, Secret delivery,
NetworkPolicy-enforcing CNI and approved Tailscale Kubernetes Operator installation.
Do not apply these manifests to existing PVCs or workloads without a transition plan.

Create these resources privately in that namespace (no secret values belong in Git):

| Resource | Required contract |
| --- | --- |
| Secret `app-database` | POSTGRES_DB, POSTGRES_USER, POSTGRES_PASSWORD and DATABASE_URL targeting postgres-service:5432, same application database |
| Secret `keycloak-database` | Independent POSTGRES_DB=ce1_keycloak, POSTGRES_USER and POSTGRES_PASSWORD |
| Secret `keycloak-bootstrap` | KC_BOOTSTRAP_ADMIN_USERNAME and KC_BOOTSTRAP_ADMIN_PASSWORD |
| Secret `keycloak-client` | KEYCLOAK_ADMIN_CLIENT_SECRET, available to API and Keycloak only |
| Secret `keycloak-browser` | Independent KEYCLOAK_BROWSER_CLIENT_SECRET for the confidential browser client |
| Secret `keycloak-enrollment` | Independent KEYCLOAK_ENROLLMENT_CLIENT_SECRET, available to API and Keycloak only |
| Secret `browser-sessions` | BROWSER_TOKEN_ENCRYPTION_KEY: stable base64-encoded32randombytes, API only |
| Secret `keycloak-fixtures` | Four DEV_*_PASSWORD values matching `.env.example`, synthetic seed accounts only |
| ConfigMap `ce1-auth-config` | KC_HOSTNAME and KEYCLOAK_ADMIN_URL = full external Keycloak HTTPS origin; KEYCLOAK_WEBAUTHN_RP_ID = Keycloak DNS hostname without port; APP_PUBLIC_ORIGIN; KEYCLOAK_BROWSER_CLIENT_ID=emergency-browser; BROWSER_TRUSTED_PROXIES=verified final ingress-hop CIDRs; KEYCLOAK_ISSUER_URL = origin/realms/emergency; KEYCLOAK_JWKS_URL = issuer/protocol/openid-connect/certs; KEYCLOAK_AUDIENCE and KEYCLOAK_CLIENT_ID = emergency-api; KEYCLOAK_ADMIN_CLIENT_ID = emergency-api-admin |
| ConfigMap `keycloak-realm` | apps/keycloak/config/emergency-realm.json, preserving its filename |
| ConfigMap `app-migrations` | Existing apps/db/migrations files, preserving filenames |

Use the existing files to create ConfigMaps, rather than duplicating realm/migration
SQL in manifests. Apply database claims/services/controllers and database policies;
wait for readiness; run/wait for the migration Job; then deploy Keycloak and the API.
Compose seed data is for demonstration; Kubernetes does not automatically seed it.
Any required operational data initialization needs its own approved execution plan.

`ingress.yaml.example` is an explicit template for two **new** operator-owned node
names, not a claim that they exist. Do not reuse the Windows node name `chub`.
Set public origins only after names are allocated and HTTPS verified; operator ingress
uses443 for each separate hostname. No Funnel annotation is present. Label only the
approved proxy namespace `ce1-ingress=tailscale` and verify actual proxy pod labels
before applying backend ingress policies. Verify kubelet health probes and CNI behavior.
Port9000 and both database services have no ingress routes. API outbound HTTPS to the
external Keycloak origin must work from pods with certificate validation enabled.

## Employee enrollment and credential management (R.5D.2)

Site administrators manage only dispatchers/responders in their current PostgreSQL
agency. Creating site administrators or call-takers through employee provisioning is
rejected. PATCH retains the existing display-name update; Keycloak owns credentials
and profile fields, while PostgreSQL owns operational role, agency and eligibility.

`POST /api/v1/site-admin/agency/operators` accepts `firstName`, `lastName`, `username`,
`email`, and `role`. The backend derives the display name and agency, generates a strong
password, creates both records with the same UUID, and assigns passwordless registration.
The201 response retains employee fields and adds `username`, `initialPassword` and
`enrollmentPath: "/auth/enroll"`. Do not cache/log the response; disclose the password
only through a secure administrator-supervised channel. It is not stored in PostgreSQL
and is never returned by ordinary employee reads. Email is not automatically verified.

R.6 must provide a common public enrollment page. It submits a top-level same-origin
POST form to `/auth/enroll`; Keycloak's dedicated required-password flow collects the
employee credentials and performs registration only when an administrator assigned it.
The fixed `/auth/enrollment-return` discards the code and redirects to the public root;
it creates no application session/cookies and makes no registration-success claim.
The employee then uses normal passkey login. There is no manual activation step.
The public frontend landing/enrollment UI is not implemented here.

All browser and enrollment requests use authenticated PAR with explicit `kc_action=""`.
Omitting that parameter does not prevent browser-added AIA in Keycloak26.3.3. Normal
callbacks recognize single-valued Keycloak action/status metadata but never use it as
authentication or enrollment evidence; unknown/duplicate parameters remain rejected.
Login/unlock retain state, nonce, PKCE and browser binding. Enrollment never exchanges
its code and its client is not an accepted operational API client. Account clients and
the emergency-realm administration console are disabled; master administration remains
available. Legacy native browser flow is disabled but its development password grant
must be disabled in the live client during rollout. The candidate API rejects operational bearer tokens regardless.

Add `KEYCLOAK_ENROLLMENT_CLIENT_ID=emergency-enrollment` and an independent enrollment
client secret. Realm import is only a fresh-install seed: existing realms require
reviewed Admin REST updates; reimport/recreation is not a migration strategy.

The following paths are relative to `/api/v1/site-admin/agency/operators/{operatorId}`:

| Method/path | Contract |
| --- | --- |
| GET `/passkeys` | `passkeys: [{id,label,createdAt}]` and `registrationPending`; creation times are Keycloak epoch milliseconds |
| POST `/passkeys/registration` | Authorize one pending registration;204 |
| DELETE `/passkeys/registration` | Cancel authorization and terminate sessions, retaining password;204 |
| DELETE `/passkeys/{credentialId}` | Revoke only the selected passkey and terminate sessions; idempotent204 |
| POST `/passkeys/recovery` | Revoke passwordless credentials/sessions and authorize replacement, retaining password;204 |
| POST `/password` | Explicit reset only; returns a newly generated `initialPassword` once |
| POST `/archive` or `/restore` | Existing200 employee response; preserve UUID/history and never restore old credentials/sessions |

Credential responses use no-store/no-referrer. No private credential data, keys or
inferred authenticator device types are returned. Frontend rendering must escape labels.
Cross-agency targets return404; unauthorized roles403; incomplete provider/store operations
503; a simultaneous employee security operation409. Retry the same authorized mutation
after a503; failed recovery deliberately leaves browser admission blocked. Recovery does
not silently reset passwords, particularly existing responder credentials.

Migration000005 adds only browser admission blocking and a not-before cutoff on users.
Recovery atomically blocks/deletes sessions, then performs Keycloak operations outside
SQL transactions. Success advances the cutoff using PostgreSQL time after acquiring the
user lock. Failure stays blocked. A namespaced per-user advisory lock serializes admin
operations across replicas; concurrent requests fail409. Admission locks users before
sessions. The strictly increasing start cutoff also acts as an operation ownership
token: completion must match it, so a stale operation cannot unblock a newer one if
the advisory-lock connection is lost. No extra column or enrollment state is used.
Admission checks the original DB-generated login timestamp. Renewal locks only its
session row. Ordinary delayed callbacks cannot recreate sessions across recovery/restore.
Apply000005 before this API; stop the API before rollback, which removes these guards.
These are not enrollment-completion fields and do not revoke native bearer tokens.
Already-running requests and uncertain cross-system/network outcomes remain limitations;
never blindly retry an uncertain COMMIT or claim distributed Keycloak/PostgreSQL atomicity.

WebAuthn remains platform-independent, with no attachment/AAGUID restriction and user
verification required. Multiple credentials are supported, but a provider may not retain
two local entries as expected. Phone, hardware-key, sync and cross-device compatibility
must be tested physically; the earlier browser surviving-passkey result is unresolved.

## Environment transition and rollback

Existing authentication and ce1-rasmus-review environments remain separate. This
configuration deliberately names new volumes and must not silently take over their
containers/data. Before a shared transition, inventory projects/PVCs, obtain protected
logical backups and independently verify restoration. Coordinate application and
Keycloak database migration separately, including UUID linkage, service credentials,
realm import semantics and stable origins. Never assume existing data is disposable.

To roll back only the R.5B.1 hostname cutover, first obtain approval and restore the
saved RP using its complete existing passwordless policy object, changing only RP ID.
Restore the old private origin/RP environment values, recreate only Keycloak with base
Compose, verify its old HTTPS administration and restore the former Windows8443 handler:

```powershell
docker compose -p ce1-r4-review --env-file infra/auth/local/r4/runtime.env -f apps/compose.yaml up -d --no-deps --pull never keycloak
tailscale serve --bg --https=8443 http://127.0.0.1:28090
docker compose -p ce1-r4-review --env-file infra/auth/local/r4/runtime.env -f apps/compose.yaml up -d --no-deps --pull never --no-build api
docker compose @tsComposeArgs stop keycloak-tailscale
```

If new administration is unavailable, restore base-only Keycloak first, then use fresh
old-origin administration to restore RP policy. Keep Windows application443 unchanged.
Keep the reviewed restricted tailnet policy, node identity, all credentials and volumes;
rolling back the hostname does not require restoring allow-all access. Do not use global
Serve reset, `down -v`, automatic database restoration or shared credential rotation.
Existing environments and records must never be treated as disposable.

References: [Keycloak hostname](https://www.keycloak.org/server/hostname),
[proxy boundary](https://www.keycloak.org/server/reverseproxy),
[realm imports](https://www.keycloak.org/server/importExport),
[Tailscale Serve](https://tailscale.com/docs/features/tailscale-serve),
[operator ingress](https://tailscale.com/docs/kubernetes-operator/ingress).

## Browser vehicle console deployment candidate (R.7)

The browser MVP uses session cookies exclusively for operational API access. Shared
JWT/JWKS and inactive native source are retained, but API middleware no longer accepts
operational bearer tokens. The canonical seed disables `emergency-api` direct grants;
existing live clients require a separately approved Admin REST update. Re-import does
not update persisted clients. Enrollment passwords and the admin service are unchanged.

The deployment candidate uses ONE API replica behind Operator HTTPS, a ClusterIP
Service, enforced NetworkPolicy and an independent lookup-only Tailscale sidecar.
The API reads WhoIs through `TAILSCALE_LOCALAPI_SOCKET`; it has no daemon state or
management credentials. UID65532 read permission and denied management permission must
be verified; a read-only socket mount does not establish authorization by itself.
Device lookups occur only for terminal discovery and console mutations. Do not make
global API readiness depend on lookup availability. Whole-Pod availability/HA is not
claimed. Lookup state is ephemeral: after Pod replacement manually register the lookup
node, apply its approved tag and verify peer visibility before using vehicle controls.

Rollout is MANUAL and has not occurred:

1. Confirm `ce1-ems` is unused in both Machines and Services. Approve a protected
   `ce1-ems-system` Operator namespace and application namespace `ce1-ems`, ingress
   tag `tag:ce1-ems-ingress` and lookup tag `tag:ce1-ems-lookup`. Use the previously
   verified pinned Operator1.106.4 installation with a privately supplied scoped Secret;
   keep API-server proxy, Funnel and SSH disabled. Do not reuse proof credentials.
2. Use an enforcing CNI. Restrict namespace/Pod/NetworkPolicy mutation to trusted
   administrators and the Operator. Audit additive ingress policies. Apply the API
   policy's exact namespace AND parent ingress/name/namespace selectors; verify actual
   generated labels. Configure only observed immediate proxy source CIDRs in
   `BROWSER_TRUSTED_PROXIES`; never substitute a broad private/cluster range.
3. Use the existing application PostgreSQL manifests with a NEW dedicated PVC and
   private ClusterIP in the application namespace for the shortest secure deployment.
   This is a proposed rollout, not permission to create it. Current Compose PostgreSQL
   has no host publication and is not directly reachable from kind. Keep it unchanged.
   If its dataset is required, obtain approval for a protected logical copy into the
   new application database; do not silently restore, relocate or expose the original.
   Keep the existing external Keycloak and its independent database unchanged.
4. Build `docker build -t <approved-api-image> -f apps/Dockerfile apps`, load/publish
   that image through the approved cluster workflow, and set it in the API Deployment.
   Create the documented ConfigMaps/Secrets privately. Apply migrations1-6 with the
   existing migration Job against ONLY the approved target; verify version6/dirty=false.
5. Apply `k8s/api-service.yaml`, `k8s/api-deployment.yaml` and the API ingress policy
   in `ce1-ems`. Apply ONLY the first document of `k8s/ingress.yaml.example`; its
   separate Keycloak example must NOT replace the existing dedicated Keycloak node.
   The initial Deployment uses Recreate to avoid overlapping manually registered pods.
6. Manually register `ce1-ems-lookup-0` with only its lookup tag. Grant the minimal
   approved outbound visibility to intended terminal peers; visibility grants are real
   network permissions, not metadata-only permissions. Verify socket permissions and
   exact originating node resolution. Do not grant the API Tailscale management access.
7. Record current Keycloak client settings. Set browser callback exactly to
   `https://ce1-ems.tail0d586b.ts.net/auth/callback`, browser post-logout return to
   `https://ce1-ems.tail0d586b.ts.net/`, and enrollment return to
   `https://ce1-ems.tail0d586b.ts.net/auth/enrollment-return`. Keep Web Origins empty,
   existing secrets, PAR/PKCE, passkey flows and Keycloak hostname/RP/issuer unchanged.
   Set `APP_PUBLIC_ORIGIN=https://ce1-ems.tail0d586b.ts.net`; verify trusted discovery
   from the API Pod. Separately disable ONLY live `emergency-api` direct grants.
8. Use fresh browser login at the new origin. An own-agency administrator associates
   a resource with the exact stable node ID; a responder explicitly claims it from
   that terminal. Node identity is a Tailscale credential identity, not hardware
   attestation. Copied cookies on the same authorized terminal remain an accepted limit.

Rollback restores the prior application build/origin and recorded client redirect
settings; preserve both databases, volumes and the dedicated Keycloak node. If rolling
back migration6, first use a build denying browser vehicle mutations, then run its down
migration ONLY on the approved target. No automatic database restoration or legacy
password-grant reactivation. Existing Compose, proof nodes and fixtures remain intact.

Verified infrastructure evidence is single-ingress/single-replica only. Independent
unauthorized physical-device HTTPS denial remains a deployment acceptance requirement;
shared-host fallback was not evidence of Operator identity forgery. Multi-replica,
ProxyGroup, failover and automated registration are deferred until after publication.

## Operator installation and legacy configuration

Before approved deployment, create the protected ce1-ems-system namespace and supply
a Secret named ce1-ems-operator-oauth with client_id and client_secret from a scoped
Tailscale OAuth client. Never put values in command arguments or tracked YAML. Approve
operator ownership of tag:ce1-ems-ingress, the lookup tag, and narrow peer-visibility grants.
With the approved cluster context selected, install the pinned controller:

```sh
helm repo add tailscale https://pkgs.tailscale.com/helmcharts
helm repo update
helm upgrade --install ce1-ems-operator tailscale/tailscale-operator \
  --version 1.106.4 --namespace ce1-ems-system \
  --set operatorConfig.hostname=ce1-ems-operator \
  --set operatorConfig.defaultTags[0]=tag:ce1-ems-operator \
  --set proxyConfig.defaultTags=tag:ce1-ems-ingress \
  --set oauthSecretVolume.secret.secretName=ce1-ems-operator-oauth \
  --set-string apiServerProxyConfig.mode=false
```

The operator tag must be admin-owned and own the ingress tag in the approved tailnet
policy. Follow the preceding rollout steps for databases, Secrets, migrations, policies,
lookup registration, exact origins and rollback. This recipe is prepared, not deployed.

The retained apps_legacy/compose.yaml requires LEGACY_DB_PASSWORD supplied privately
to Compose. Both database initialization and its application DSN use that variable.
For existing legacy data, use its existing password until separately approved rotation;
changing an initialization variable does not rotate an existing database password.
The previous literal remains in Git history and requires rotation if still used.
