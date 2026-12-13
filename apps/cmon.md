# Application Server Design Guide

## Scope

The MVP includes operational incident coordination, assignments, resource/operator administration, Keycloak authentication, and filtered operational views. System administration, coalition management are out of scope.

## Architecture

The current application is browser-first for dispatchers, call-takers, site
administrators and vehicle responders. Reuse the Svelte screens and existing BFF;
native Wails source is retained only for potential future support. R.7 covers
Tailscale device authentication and browser vehicle-session binding. It must not
weaken the current browser vehicle-mutation restrictions before binding exists.
Incident APIs no longer expose `proximateLandmarks`; the nullable legacy database
column is retained unused, without rewriting migrations or deleting stored data.

```text
HTTP -> handler -> application service -> domain -> repository -> PostgreSQL
```

- Transport authenticates, decodes/encodes HTTP, and maps application errors to HTTP responses.
- Application services authorize, coordinate repositories, define transaction boundaries, and convert application/domain DTOs.
- Domain code validates values, state transitions, and invariants. It has no HTTP, database, or identity-provider dependency.
- Repositories translate domain/application DTOs to database queries and rows. They never decide permissions. Prefer GORM models and query composition; use raw SQL only where the persistence contract cannot be expressed otherwise.
- Dependencies point inward: transport imports application; application imports domain; repositories import domain; application owns repository interfaces.

Each layer has its own DTO. The caller converts to the next layer's DTO. Repositories alone convert domain objects to/from database rows.

Implement each use case as a cohesive vertical slice. Keep its transport handler, application use case, domain model, repository operations, and DTO conversions with the layer's owner of that use case. Choose that owner from the operation's primary scope, not from an incidental entity it touches. Shared helpers are for genuinely cross-cutting concerns, not a substitute for ownership.

Use established complete vertical slices as the reference for new work. Preserve the same dependency direction, DTO handoff, validation boundary, authorization boundary, and error mapping rather than introducing a parallel pattern.

The API command is the composition root. It selects concrete infrastructure, wires dependencies through application-owned interfaces, and starts the transport. It contains no business rules.

| Layer | Request type | Response type |
|---|---|---|
| Transport | `{verb}{object}Request` | `{object}Response` |
| Application | `{Verb}{Object}Command` | `{Object}Result` |
| Domain | `{Verb}{Object}Domain` | `{Object}` |
| Repository | domain DTO | domain DTO |

## Authentication And Identity

Keycloak is the sole authentication authority. PostgreSQL is the sole authority for application roles, agency membership, account status, and operational authorization facts.

- Clients send `Authorization: Bearer <access-token>` on every protected request.
- The Fyne client runs on vehicle terminals. A terminal lists its registered responders; a responder selects themselves and enters a 4-digit PIN, which Keycloak validates as part of authentication. A responder not registered on that terminal supplies their username and PIN instead.
- Middleware validates issuer, signing key, expiry, audience, and subject.
- Invalid or malformed tokens return `401 Unauthorized`.
- The token subject identifies the PostgreSQL user record used when issuing the token. The API does not load that record to validate an otherwise valid token.
- Keycloak authenticates users and issues a signed subject claim. PostgreSQL stores the user's role and agency membership, which the application loads for each protected operational use case.
- The request identity contains only the validated subject ID. Clients must not supply identity fields separately.
- A token with valid signature, issuer, audience, expiry, and subject is authenticated. Application services load the caller's PostgreSQL user record before operational authorization. Authenticated identity and options endpoints may not require a user record.
- Role and agency changes take effect as soon as they commit in PostgreSQL. Logout must invalidate the user's authentication so a logged-out token cannot authorize another request.
- Coalition membership, ownership, assignment state, crew membership, and visibility grants are loaded from PostgreSQL as needed for authorization.

Runtime configuration supplies the Keycloak issuer URL, JWKS URL, and API audience. The exact values vary by environment; token behavior does not.

## Roles And Agencies

Each user has exactly one PostgreSQL-backed application role.

- The controlled provisioning workflow creates the Keycloak account and the PostgreSQL user record together, assigning the role and agency membership before operational access.
- Ordinary API request bodies never create or change a user's role or agency membership.

| Role | Agency | MVP responsibility |
|---|---|---|
| Dispatcher | One EMS agency | Own and coordinate incidents; request resources. |
| Responder | One EMS agency | Respond to and complete assignments; work as vehicle crew. |
| Call-taker | One call-center agency | Read incidents and submit incident information. |
| Site administrator | One agency | Manage that agency's profile, resources, and operators. |

Agencies may belong to multiple preconfigured, read-only coalitions. Visibility and assignability use the union of an agency's coalition memberships: two agencies can access each other's agencies, incidents, operators, and resources when they share at least one coalition. This applies regardless of how many coalitions either agency belongs to. Incidents do not capture or belong to a coalition. Operators and resources belong to one agency while active.

## Authorization

Authorization is enforced in the application layer through one shared policy. The caller's PostgreSQL-backed role determines the actions and endpoints they may use; their authenticated token subject, PostgreSQL agency, coalition memberships, and loaded resource facts determine the allowed resource scope.

- Handlers do not contain permission decisions.
- Policies receive the loaded caller user, named action, command context, and loaded resource facts where needed.
- Policies return an action decision and, for reads, a generic visibility scope.
- Scope contains caller-user facts and recognised access bases; repositories translate scope to SQL joins/predicates. Coalition scopes include the union of all coalitions for the caller's agency.
- Repositories receive scope and filters, never HTTP requests, bearer tokens, or raw claims.
- Collection and individual reads are always database-scoped. Loading then filtering in memory is forbidden.

### Lookup And Error Rules

| Situation | Result |
|---|---|
| Invalid/missing token | `401 Unauthorized` |
| Resource absent or outside visibility scope | `404 Not Found` |
| Visible resource, action denied | `403 Forbidden` |
| Valid workflow command in invalid state | `409 Conflict` |
| Invalid request/filter | `400 Bad Request` |

### Access Bases

Policies may use these facts when constructing scope or deciding actions:

- Own agency.
- Shared coalition membership.
- Resource allocation and accepted assignment.
- Active assignment crew membership.

## Transactions

- A use case changing multiple resources runs in one database transaction at the application-service boundary. All changes commit or all roll back.

## Operational Rule Configuration

Eligible values and associations, are specified within the database retrieved through the /opt/ endpoints. These are populated on the client device post login.

## Data Model Boundaries

Migrations are the authoritative persistence contract. Domain and transport concepts must be deliberately mapped to that contract; do not infer fields, states, or relationships from documentation, naming, or a neighboring use case. While the MVP schema remains unreleased, update `000001_create_mvp_schema` for new persistence requirements. After deployment, add forward-only migrations and do not rewrite applied migrations.

## Incident Design

### Ownership And Visibility

- Creating an incident requires a call-taker. The call-taker selects a dispatcher from an agency sharing at least one coalition with the call-taker's agency. That dispatcher becomes the owner: `owner_user_id`; their agency becomes `owner_agency_id`. Ownership is fixed at creation and is not derived from coalition membership later.
- Only the current owner updates canonical incident fields, resolves, cancels, or closes the incident.
- Call-takers and dispatchers can read incidents owned by agencies sharing at least one coalition with their own agency.
- An agency becomes involved when one of its resources is requested. A rejected request revokes that request's visibility from the responder logged into the requested resource. Accepted or completed involvement remains visible for the incident lifetime.
- A responder becomes involved only after accepting an assignment, or when registered in its active crew. The responder who completes an assignment retains read-only incident visibility for the incident's lifetime; this does not preserve assignment, crew or incident mutation rights.

### Lifecycle

| From | Action | To | Effect |
|---|---|---|---|
| Open | First assignment accepted | In Progress | Acceptance and transition are atomic. |
| Open | Cancel | Cancelled | Free all active assignments atomically. |
| In Progress | Resolve | Resolved | Free all active assignments atomically. |
| In Progress | Cancel | Cancelled | Free all active assignments atomically. |
| Resolved | Close | Closed | Incident becomes immutable. |
| Cancelled | Close | Closed | Incident becomes immutable. |

Owners may patch canonical incident fields in Open, In Progress, Resolved, and Cancelled states. Closed incidents are immutable.

## Resource, Operator, And Assignment Design

### Resources

- A resource is a vehicle equipped with one terminal. It belongs to an agency and has identifying, classification, and descriptive data. Its persisted shape follows the migration contract.
- Availability and operational status are distinct. Availability is `available` when a vehicle is unassigned and `unavailable` when it has an active assignment. Operational status is `operational` when the vehicle is functional and ready for action, or `nonoperational` when it cannot be used.
- `resources.manned_by_user_id` records the responder currently authenticated at that resource's terminal. A resource is manned exactly when this value is non-null, and a responder may man only one resource at a time. The terminal authentication flow establishes and clears this PostgreSQL-backed operational fact.
- A vehicle with a requested or accepted assignment cannot receive another assignment. A nonoperational vehicle cannot be requested.
- Archiving prevents selection and new assignments.
- Archiving a vehicle sets its operational status to nonoperational.
- Site administrators administer only resources in their agency.
- Call-takers cannot use global resource listings, but may use agency-nested resource listings within their normal agency visibility scope.

### Operators

- Operator availability is derived from the resource currently assigned to the operator, when applicable. There is no separate active/inactive account-status field.
- Restore does not restore past assignments or crew membership.
- Site administrators create, update, archive, and restore operators in their own agency only.
- Role changes are performed by the controlled provisioning workflow, not through ordinary API request bodies. That workflow creates the Keycloak account and PostgreSQL user record together.

### Assignments

| State | Allowed transitions |
|---|---|
| Requested | Accept(Responder), reject(Responder), cancel(Dispatcher) |
| Accepted | Complete(Accepting responder), cancel(Accepting responder or Dispatcher) |
| Rejected, Cancelled, Completed, Freed | Terminal |

- One resource may have one active assignment (`requested` or `accepted`) at a time.
- The dispatcher owner may request additional resources.
- Each resource request targets one vehicle resource. A resource cannot be requested unless `manned_by_user_id` identifies a responder authenticated at its terminal; that responder is the only responder who may accept or reject the request on the resource's behalf.
- Completing releases only that resource and does not change incident state.
- Resolving or cancelling an incident atomically frees all of its active assignments.
- Before acceptance, only the responder logged into the requested resource's terminal may accept or reject the request. The dispatcher owner may view and cancel it.
- Acceptance records that responder as the accepting responder and makes them involved in the incident. Only the accepting responder may complete or cancel the assignment or add or remove active crew members.
- Acceptance automatically adds the accepting responder to the assignment's active crew.
- Crew additions require an active, non-archived responder from the vehicle's own agency; shared coalition membership alone is insufficient. Only the accepting responder may add or remove crew, and only while the assignment is accepted. Historical crew records are preserved.
- A dispatcher may cancel an assignment in either requested or accepted state.

## API

All collection endpoints apply scope first, then filters. Filters may narrow but never broaden visibility. Invalid filters return `400`. Valid empty results return `200` with an empty collection. Collections use bounded `limit` and opaque `cursor` pagination.

### Identity and Options

| Method | Path | Purpose |
|---|---|---|
| GET | `/api/v1/me` | Return user name and ID, role, agency name and ID, and agency coalitions. |
| GET | `/api/v1/opt/incident` | Configured incident values. Available to any middleware-authenticated subject. |

### Operational Incidents

| Method | Path | Purpose |
|---|---|---|
| GET | `/api/v1/ops/incidents` | Scoped list. Filters: `status`, `agencyId`, `priority`, `type`, `limit`, `cursor`. Defaults to Open, In Progress, Cancelled. |
| POST | `/api/v1/ops/incidents` | Call-taker creates an Open incident and selects its dispatcher owner. |
| GET | `/api/v1/ops/incidents/{incidentId}` | Scoped incident detail. |
| PATCH | `/api/v1/ops/incidents/{incidentId}` | Owner updates canonical fields. |
| POST | `/api/v1/ops/incidents/{incidentId}/resolve` | Resolve and release active assignments. |
| POST | `/api/v1/ops/incidents/{incidentId}/cancel` | Cancel the incident and free active assignments. |
| POST | `/api/v1/ops/incidents/{incidentId}/close` | Close a resolved or cancelled incident. |
| GET | `/api/v1/ops/incidents/{incidentId}/assignments` | Scoped incident assignments. Filters: `status`, `limit`, `cursor`. |
| POST | `/api/v1/ops/incidents/{incidentId}/assignments` | Dispatcher requests a staffed vehicle resource. |
### Assignments And Crew

| Method | Path | Purpose |
|---|---|---|
| GET | `/api/v1/ops/assignments` | Scoped list. Filters: `incidentId`, `resourceId`, `status`, `agencyId`, `limit`, `cursor`. Defaults to active. |
| GET | `/api/v1/ops/assignments/{assignmentId}` | Scoped assignment detail. |
| POST | `/api/v1/ops/assignments/{assignmentId}/accept` | Accept request. |
| POST | `/api/v1/ops/assignments/{assignmentId}/reject` | Reject request. |
| POST | `/api/v1/ops/assignments/{assignmentId}/cancel` | Cancel non-terminal assignment. |
| POST | `/api/v1/ops/assignments/{assignmentId}/complete` | Complete accepted assignment. |
| GET/POST | `/api/v1/ops/assignments/{assignmentId}/crew` | List crew or add responder to accepted assignment. |
| DELETE | `/api/v1/ops/assignments/{assignmentId}/crew/{userId}` | Remove a responder from the active crew. |

### Operational Reference Views

| Method | Path | Purpose |
|---|---|---|
| GET | `/api/v1/ops/agencies` | Scoped agencies. Filters: `coalitionId`, `agency_type`, `limit`, `cursor`. |
| GET | `/api/v1/ops/agencies/{agencyId}` | Scoped agency detail. |
| GET | `/api/v1/ops/agencies/{agencyId}/resources` | Scoped agency resources. |
| GET | `/api/v1/ops/agencies/{agencyId}/operators` | Scoped agency operators. |
| GET | `/api/v1/ops/resources` | Scoped resources. Filters: `agencyId`, `type`, `availability`, `incidentId`, `limit`, `cursor`. |
| GET | `/api/v1/ops/resources/{resourceId}` | Scoped resource detail. |
| PUT/DELETE | `/api/v1/ops/resources/{resourceId}/manning` | Responder claims or clears their own vehicle-terminal session. |
| GET | `/api/v1/ops/resources/{resourceId}/assignments` | Scoped resource history. |
| GET | `/api/v1/ops/operators` | Scoped operators. Filters: `agencyId`, `role`, `availability`, `limit`, `cursor`. |
| GET | `/api/v1/ops/operators/{operatorId}` | Scoped operator detail. |
| GET | `/api/v1/ops/operators/{operatorId}/activeAssignment` | Requires both operator visibility and normal assignment visibility. |

### Site Administration

| Method | Path | Purpose |
|---|---|---|
| GET/PATCH | `/api/v1/site-admin/agency` | Read/update own agency profile. |
| GET/POST | `/api/v1/site-admin/agency/resources` | List/onboard own-agency resources. Lists accept `includeArchived`. |
| GET/PATCH | `/api/v1/site-admin/agency/resources/{resourceId}` | Read/update own resource. |
| POST | `/api/v1/site-admin/agency/resources/{resourceId}/operational-status` | Set `isOperational`. |
| POST | `/api/v1/site-admin/agency/resources/{resourceId}/archive` | Archive a resource and mark it nonoperational. |
| POST | `/api/v1/site-admin/agency/resources/{resourceId}/restore` | Restore resource. |
| GET/POST | `/api/v1/site-admin/agency/operators` | List/onboard own-agency operators. Lists accept `includeArchived`; onboarding provisions the Keycloak account and PostgreSQL user record together. |
| GET/PATCH | `/api/v1/site-admin/agency/operators/{operatorId}` | Read/update own operator, excluding role. |
| POST | `/api/v1/site-admin/agency/operators/{operatorId}/archive` | Archive inactive operators. |
| POST | `/api/v1/site-admin/agency/operators/{operatorId}/restore` | Restore operators. |


### R.4 deployment boundary

Tailscale Serve terminates private client HTTPS; loopback/private-network HTTP is
accepted within the trusted MVP infrastructure boundary. Application and Keycloak
use separate PostgreSQL instances, credentials, volumes and restricted database
networks. PostgreSQL remains the operational authorization authority. This transport
foundation is complemented by the R.5B.2 browser sessions below; vehicle/device
authentication remains deferred.


### R.5 browser policy

Call-takers, dispatchers, site administrators and responders may authenticate through
the browser; current operational role, agency and eligibility remain PostgreSQL-owned.
The approved browser design uses Keycloak passwordless WebAuthn and a confidential
code/PKCE BFF, server-only tokens and opaque PostgreSQL sessions. Session policy is
five-minute access tokens, twelve-hour maximum, automatic renewal, thirty-minute human
inactivity lock/WebAuthn unlock, then local revocation before Keycloak logout.
R.5B.2 implements the code/PKCE BFF, hashed opaque PostgreSQL sessions, current PG
identity resolution, exact same-origin cookie mutation checks and immediate local
logout. The existing GET /api/v1/me is the session/profile endpoint. R.5C.1 renews signed tokens on demand using encrypted refresh credentials and shared
PostgreSQL row locks. Normal active usage needs no five-minute reauthentication; the
original twelve-hour deadline never moves. R.5C.2 enforces30minute human inactivity independently of renewal: ordinary requests
and polls never count as activity. POST /auth/activity records eligible same-origin
browser interaction with minute-level coalescing. Locked requests return401/session_locked;
POST /auth/unlock requires fresh same-user WebAuthn and atomically rotates credentials
without moving original creation/12h expiry. R.5C.3 revokes locally before a303 to
Keycloak client-ID logout; R.6 must use a top-level same-origin POST form and handle
provider confirmation. Local revocation survives abandoned/unavailable provider logout.
R.6 must connect real interaction signals; no frontend activity implementation exists here.
Browser sessions explicitly deny vehicle manning, responder assignment mutations and
crew mutations; dispatcher cancellation remains allowed. Current bearer vehicle operations
also lack the future R.7 terminal binding. Enrollment is administrator-supervised after
identity verification. Strong generated passwords remain in Keycloak, but normal browser
login/unlock stay passkey-only. Additional passkeys and recovery require own-agency
site-administrator authorization. Confidential mandatory PAR pins an empty kc_action;
account/alternative browser paths cannot offer self-service registration. R.5D.2 recovery
blocks browser admission and revokes sessions before provider work; failure stays blocked
for authorized retry. These browser guards do not revoke native bearer tokens (R.7).
Local application/Keycloak ingress now uses
distinct trusted HTTPS hostnames; the containerized Keycloak node is opt-in development
infrastructure, separate from the intended Kubernetes Operator ingress topology.

R.7 browser console authority additionally requires the trusted originating Tailscale
node to match the resource's manually assigned stable node ID and an explicit current
session claim. PostgreSQL remains the authorization authority. Lock/unlock never
silently grants console control; only the original accepter may reclaim accepted work.
Authentication termination preserves assignments and crew. Dispatcher cancellation and
allocation retain existing rules. Operational bearer selection is disabled; native
source, retained enrollment passwords, JWKS and service authentication are preserved.
