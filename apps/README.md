# Paula application: local HTTPS authentication prototype

## Temporary integration prototype

This branch, test/single-crud-with-auth, is a temporary proof of concept based on
Paula's incident implementation. It is not the final authentication implementation.

Real dispatcher passkey login, incident creation, listing, PostgreSQL persistence
and application-session logout were verified. Real operator login and frontend
access denial were also verified. Direct live operator API denial and natural
session expiry remain unverified.

Logout revokes the application session but does not end Keycloak SSO; account
switching has a known limitation. Fresh-machine setup has not been independently
verified. Historical phase notes below describe earlier checkpoints.

The inherited literal database credential in apps_legacy/compose.yaml and
apps_legacy/api/main.go already exists on the remote Paula branch. It remains an
unresolved, pre-existing security concern requiring team coordination; its safety
or exclusive disposable use has not been established.

Run this application from the integration/paula-auth worktree. The Go backend
uses Keycloak/OIDC and PostgreSQL sessions. P4 connects Paula's React login,
dashboard, incident form and logout to those existing endpoints. Full live
browser/passkey and incident-persistence verification is reserved for P5.

## Prerequisites

- Keycloak is already running at https://localhost:8443, realm ce1-dev,
  confidential client ce1-bff-dev, audience ce1-api and the existing callback
  https://127.0.0.1:8444/auth/callback. No live changes are needed.
- The dedicated ce1_paula_app database at 127.0.0.1:55433 has clean migration 6.
  See [database operations](../infra/app/README.md). Do not run auth fixtures or
  authdev against this persistent application database.
- Existing trusted CA, IP-SAN 127.0.0.1 certificate and matching private key are
  readable by the local developer. No certificates or secrets belong in Git.
- Port 8444 is free. Never run authdev and this API on that port simultaneously.

This entry point is explicitly a development-only, direct-TLS prototype. It
requires environment development and port 8444, binds only 127.0.0.1 and has no
HTTP or forwarded-header fallback. Existing Kubernetes/HTTP deployment commands
are not compatible with this prototype and are not modified here.

## Private configuration and startup

From the integration repository root, privately load the existing local settings.
This example assumes the original authentication checkout is its sibling; on
another machine provide your own approved secret/certificate paths. Do not copy
private keys into tracked directories or echo the settings.

~~~powershell
$db = ConvertFrom-StringData (Get-Content infra/app/local/postgres.env -Raw)
$authLocal = Join-Path (Resolve-Path '../CE1-Group-3').Path 'infra/auth/local'
$kc = ConvertFrom-StringData (Get-Content (Join-Path $authLocal 'ce1-auth-local.env') -Raw)
$env:DATABASE_URL = 'postgres://ce1_paula_app:' + [Uri]::EscapeDataString($db.POSTGRES_PASSWORD) + '@127.0.0.1:55433/ce1_paula_app?sslmode=disable'
$env:AUTH_BFF_CLIENT_SECRET = $kc.AUTH_BFF_CLIENT_SECRET
$env:AUTH_CA_FILE = Join-Path $authLocal 'tls/rootCA.pem'
$env:TLS_CERT_FILE = Join-Path $authLocal 'tls/authdev.pem'
$env:TLS_KEY_FILE = Join-Path $authLocal 'tls/authdev-key.pem'
$db.Clear()
$kc.Clear()
Set-Location apps
go run -mod=readonly ./cmd/api
~~~

Use a dedicated shell and close it when finished; the running process requires
its environment settings. Prefer DATABASE_URL over -pgsock so credentials are
not process arguments. Flag help does not print the environment-supplied URL.

Public configuration flags retain explicit defaults:
-port 8444, -environment development,
-issuer https://localhost:8443/realms/ce1-dev,
-oidc-client ce1-bff-dev, -api-audience ce1-api, -web-dir web/dist.
Do not change origin/port without separately reviewing Keycloak callback settings.

Startup loads and verifies the certificate/key, validity, IP SAN and CA chain.
The CA is explicitly used for trusted Keycloak discovery, JWKS and token exchange.
No TLS verification is disabled. The existing GORM connection is opened once;
its db.DB() pool is also passed to AuthStore, not opened again for authentication.

Local PostgreSQL sslmode=disable and the development database owner remain local
exceptions; certificate-verified database TLS and least-privilege deployment roles
are still required.

## Frontend build requirement

The server serves built React assets on the same HTTPS origin as the API:

~~~powershell
cd apps/web
npm ci
npm run build
~~~

These commands build static assets; do not start another frontend server or use
the historical HTTP Vite proxy for this prototype. P4 completed the install,
tests and Vite production build without changing the dependency lockfile.
Without web/dist/index.html, / still reports the build requirement with 503.

On this host Node/npm are not installed. The approved alternative uses a temporary
Node build container, no published ports and only the web directory mounted.
From the integration repository root:

~~~powershell
$web = (Resolve-Path apps/web).Path
docker run --rm --mount "type=bind,source=$web,target=/work" --workdir /work node:24.11.1-bookworm-slim sh -c 'npm ci && npm test && npm run build'
~~~

Only generated node_modules and dist remain under their existing Git exclusions.
No secrets, certificates or database settings are passed to the build container.
The normal Go startup command above serves the resulting assets at
https://127.0.0.1:8444; there is no second frontend server.

## Frontend session and incident flow

- Every page load checks /auth/me before showing protected screens. While checking,
  show loading; 401 shows login, missing dispatcher role shows access denied, and
  service errors show an explicit retryable error instead of a successful login.
- Login is a normal browser form POST to /auth/login. Keycloak handles passkeys;
  the callback returns to /, where /auth/me must confirm the session again.
- The dashboard fetches the complete /v1/incident array on mount and manual
  refresh, with loading, empty and error states. Returning after confirmed 201
  creation remounts it and fetches persisted data again. Reloading the browser
  repeats session bootstrap and listing; no incident browser-storage database.
- The existing incident payload/form validation are preserved. Same-origin fetches
  send cookies; the browser supplies Origin. A pending-request guard prevents
  duplicate submissions. Validation messages are shown; no write retry loop.
- Protected 401 returns to login, 403 shows access denied, and 503 shows a temporary
  service error. Unexpected server error bodies are not displayed.
- Logout posts to /auth/logout and clears frontend authenticated state only after
  confirmed 204 (or recognizes an already-invalid session on 401). Server failures
  retain the state and show an error; the UI does not claim revocation succeeded.
- Cookies remain HttpOnly; tokens, session secrets and credentials are never
  placed in localStorage/sessionStorage or exposed to JavaScript.

The dashboard displays actual ID, type, priority, status, description, address,
location description and coordinates. Creation time is not in the current API
JSON; it is not invented or inferred. Adding that field needs a separately
approved API change. The backend remains the authorization boundary.

## Routes and permissions

| Route | Behavior |
| --- | --- |
| POST /auth/login | Exact Origin, state/nonce/browser binding and PKCE S256 |
| GET /auth/callback | One-time callback, confidential code exchange, strict token validation and atomic session replacement |
| GET /auth/me | Application UUID and role snapshot; missing/invalid session 401 |
| POST /auth/logout | Same-origin local session revocation; not Keycloak SSO logout |
| POST /v1/incident | Authenticated dispatcher only; existing request and 201 response unchanged |
| GET /v1/incident | Authenticated dispatcher only; complete JSON array of existing incident objects, [] when empty |
| GET /v1/incident/options | Existing non-sensitive public catalogue |
| GET/PATCH /v1/incident/{id} | Authenticated requests denied until permissions are approved |

Listing uses stable created_at_utc (NULL first), then UUID ordering, without
pagination or filters. It intentionally returns the complete collection for this
small prototype. Bound response size/pagination before using it at production scale.

Authentication and authorization remain separate: session lookup supplies the
existing application UUID/roles, then the application policy decides permission.
A nonzero UUID with dispatcher role can create/list; administrator, operator and
responder roles have no implied permission. Roles are validated snapshots, not
request-body or query values.

All unsafe /v1/ methods pass RequireSameOrigin before incident handling. Missing,
null, duplicate or mismatched Origin is rejected with 403. With valid transport/
Origin, missing, expired or unknown sessions return 401; store failures return
generic 503; authenticated permission failures return generic 403. Neither raw
authentication errors nor tokens/secrets are returned or logged.

All paths require direct TLS and exact Host. /auth/ and /v1/ prefixes are retained.
Secure, HttpOnly, SameSite=Lax host-only cookies and existing login validation
remain unchanged. Responses are no-store; auth responses use no-referrer and the
static HTML page uses same-origin to preserve form Origin behavior.
The pass-through router middleware is not a security bypass: per-handler session
authentication and service authorization remain the enforcement points.

## Verification and limits

~~~powershell
# From apps; no database-writing opt-in flags.
go test -mod=readonly ./... -count=1
go test -mod=readonly -tags authdev ./... -count=1
go vet -mod=readonly -tags authdev ./...
~~~

Focused tests use in-memory session/repository doubles, temporary test TLS
certificates and GORM DryRun. They check permitted creation/listing, complete and
empty arrays, role/session failures, sanitized store errors, rejected requests
performing no incident writes, CSRF, default denials, route prefixes and TLS.
Existing HTTP authentication regressions retain wrapped-error coverage with only
Paula's tracer constructor adapted. Existing OIDC/login/store tests remain intact.

During P3, a temporary real API process was started with existing private settings for
trusted HTTPS anonymous/rejected-request smoke checks, then stopped. It verified
loopback ownership, live discovery, database startup, 401 me/list, public options
200, callback validation and Origin denials. Root correctly returned 503 because
assets were not built. No persistent incident, identity, login-transaction or
session fixture was created. No live Keycloak setting or database schema changed.

During P4, a temporary HTTPS check confirmed the built root HTML and its JavaScript/CSS assets return 200 on the same origin, with the existing privacy/form headers. Unauthenticated protected requests still return 401 and missing-Origin mutations return 403. The process was stopped, and the application database remained empty with clean migration 6.

P4 added 15 dependency-free frontend API tests using Node's built-in test runner.
Run npm test from apps/web, or use the build-container command above. Tests mock
fetch; no live login, incidents or database fixtures are created. There is no
existing React component/browser test framework and none was added.

Full browser/passkey testing through this application has not been performed.
P5 must manually verify dispatcher login, PostgreSQL incident creation/listing,
refresh persistence, non-dispatcher denial, logout revocation and expired-session
handling. Session refresh, immediate account/role revocation, device authentication
and deployment TLS topology remain outside this prototype.
