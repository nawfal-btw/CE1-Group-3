# Application Server Design Guide

## Scope

The MVP includes operational incident coordination, assignments, resource/operator administration, Keycloak authentication, and filtered operational views. System administration, coalition management are out of scope.

## Architecture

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
- A responder becomes involved only after accepting an assignment, or when registered in its active crew.

### Contributions

Contributions are the only non-owner mechanism for proposing canonical incident changes.

| Rule | Behavior |
|---|---|
| Who may submit | Call-takers and dispatchers with read visibility, plus responders who have accepted an assignment for the incident or are in its active crew |
| Content | Any mutable incident field: type, priority, description, location fields, and a lifecycle-valid status transition |
| Before review | Contributor may edit or cancel. |
| Review | Owner starts review, permanently locking the contribution. |
| Decision | Owner accepts the proposed override or rejects each proposed field independently. Accepting a status override performs the corresponding lifecycle transition and all of its atomic effects. |

- Only the contribution author and incident owner may read a contribution.
- The author may edit or cancel only before review locks it.
- The owner accepts an individual proposed field as the new canonical value or rejects it; the owner never edits contribution content.
- A responder may contribute only after accepting an assignment for the incident. Being the target of a requested assignment is insufficient.


### Lifecycle

| From | Action | To | Effect |
|---|---|---|---|
| Open | First assignment accepted | In Progress | Acceptance and transition are atomic. |
| Open | Cancel | Cancelled | Cancel all active assignments atomically. |
| In Progress | Resolve | Resolved | Cancel all active assignments atomically. |
| In Progress | Cancel | Cancelled | Cancel all active assignments atomically. |
| Resolved | Close | Closed | All contribution fields must be accepted or rejected. |
| Cancelled | Close | Closed | All contribution fields must be accepted or rejected. |

Owners may patch canonical incident fields and review contributions in Open, In Progress, Resolved, and Cancelled states. Contributors may submit or edit unlocked contributions in those states. Closed incidents are immutable.

## Resource, Operator, And Assignment Design

### Resources

- A resource is a vehicle equipped with one terminal. It belongs to an agency and has identifying, classification, and descriptive data. Its persisted shape follows the migration contract.
- Availability and operational status are distinct. Availability is `available` when a vehicle is unassigned and `unavailable` when it has an active assignment. Operational status is `operational` when the vehicle is functional and ready for action, or `nonoperational` when it cannot be used.
- `resources.manned_by_user_id` records the responder currently authenticated at that resource's terminal. A resource is manned exactly when this value is non-null, and a responder may man only one resource at a time. The terminal authentication flow establishes and clears this PostgreSQL-backed operational fact.
- A vehicle with a requested or accepted assignment cannot receive another assignment. A nonoperational vehicle cannot be requested.
- Archiving prevents selection and new assignments. A resource or operator with an active assignment cannot be archived.
- Archiving a vehicle sets its operational status to nonoperational.
- Site administrators administer only resources in their agency.

### Operators

- Operators have an account status: active/inactive lifecycle.
- Inactive prevents new operational activity while retaining history. Restore does not restore past assignments or crew membership.
- Site administrators create, update, archive, and restore operators in their own agency only.
- Role changes are performed by the controlled provisioning workflow, not through ordinary API request bodies. That workflow creates the Keycloak account and PostgreSQL user record together.

### Assignments

| State | Allowed transitions |
|---|---|
| Requested | Accept(Responder), reject(Responder), cancel(Dispatcher) |
| Accepted | Complete(Accepting responder), cancel(Accepting responder or Dispatcher) |
| Rejected, Cancelled, Completed, Freed | Terminal |

- One resource may have one active assignment (`requested` or `accepted`) at a time.
- The dispatcher owner may request another resource. A responder with an accepted assignment may submit an additional-resource proposal, but the dispatcher must confirm it before the request is created.
- Each resource request targets one vehicle resource. A resource cannot be requested unless `manned_by_user_id` identifies a responder authenticated at its terminal; that responder is the only responder who may accept or reject the request on the resource's behalf.
- Completing releases only that resource and does not change incident state.
- Resolving or cancelling an incident atomically frees all of its active assignments.
- Before acceptance, only the responder logged into the requested resource's terminal may accept or reject the request. The dispatcher owner may view and cancel it.
- Acceptance records that responder as the accepting responder and makes them involved in the incident. Only the accepting responder may complete or cancel the assignment or add or remove active crew members.
- Acceptance automatically adds the accepting responder to the assignment's active crew.
- A dispatcher may cancel an assignment in either requested or accepted state.
- For an additional-resource proposal, dispatcher confirmation occurs before an assignment is created. The proposal does not reserve a resource, expose a requested assignment, or create responder involvement until the dispatcher confirms it.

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
| POST | `/api/v1/ops/incidents/{incidentId}/close` | Close resolved/cancelled incident after review. |
| GET | `/api/v1/ops/incidents/{incidentId}/assignments` | Scoped incident assignments. Filters: `status`, `limit`, `cursor`. |
| POST | `/api/v1/ops/incidents/{incidentId}/assignments` | Dispatcher requests a staffed vehicle resource. |
| GET/POST | `/api/v1/ops/incidents/{incidentId}/assignment-proposals` | List proposals or let an accepting responder propose an additional resource. |
| POST | `/api/v1/ops/incidents/{incidentId}/assignment-proposals/{proposalId}/confirm` | Dispatcher confirms a proposal and creates the request. |
| POST | `/api/v1/ops/incidents/{incidentId}/assignment-proposals/{proposalId}/reject` | Dispatcher rejects a proposal. |

### Contributions 

| Method | Path | Purpose |
|---|---|---|
| GET/POST | `/api/v1/ops/incidents/{incidentId}/contributions` | List visible contributions or submit one. |
| GET/PATCH | `/api/v1/ops/incidents/{incidentId}/contributions/{contributionId}` | Author or owner reads; author edits an unlocked own contribution. |
| POST | `/api/v1/ops/incidents/{incidentId}/contributions/{contributionId}/cancel` | Cancel unlocked own contribution. |
| POST | `/api/v1/ops/incidents/{incidentId}/contributions/{contributionId}/review` | Owner starts review and locks contribution. |
| POST | `/api/v1/ops/incidents/{incidentId}/contributions/{contributionId}/fields/{fieldName}/accept` | Owner accepts a field override. |
| POST | `/api/v1/ops/incidents/{incidentId}/contributions/{contributionId}/fields/{fieldName}/reject` | Owner rejects a field. |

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
| GET | `/api/v1/ops/agencies` | Scoped agencies. Filters: `coalitionId`, `branch`, `limit`, `cursor`. |
| GET | `/api/v1/ops/agencies/{agencyId}` | Scoped agency detail. |
| GET | `/api/v1/ops/agencies/{agencyId}/resources` | Scoped agency resources. |
| GET | `/api/v1/ops/agencies/{agencyId}/operators` | Scoped agency operators. |
| GET | `/api/v1/ops/resources` | Scoped resources. Filters: `agencyId`, `type`, `availability`, `incidentId`, `limit`, `cursor`. |
| GET | `/api/v1/ops/resources/{resourceId}` | Scoped resource detail. |
| GET | `/api/v1/ops/resources/{resourceId}/assignments` | Scoped resource history. |
| GET | `/api/v1/ops/operators` | Scoped operators. Filters: `agencyId`, `role`, `availability`, `limit`, `cursor`. |
| GET | `/api/v1/ops/operators/{operatorId}` | Scoped operator detail. |
| GET | `/api/v1/ops/operators/{operatorId}/assignments` | Scoped operator assignment history. |

### Site Administration

| Method | Path | Purpose |
|---|---|---|
| GET/PATCH | `/api/v1/site-admin/agency` | Read/update own agency profile. |
| GET/POST | `/api/v1/site-admin/agency/resources` | List/onboard own-agency resources. |
| GET/PATCH | `/api/v1/site-admin/agency/resources/{resourceId}` | Read/update own resource. |
| POST | `/api/v1/site-admin/agency/resources/{resourceId}/availability` | Set availability. |
| POST | `/api/v1/site-admin/agency/resources/{resourceId}/archive` | Archive a resource without an active assignment and mark it nonoperational. |
| POST | `/api/v1/site-admin/agency/resources/{resourceId}/restore` | Restore resource. |
| GET/POST | `/api/v1/site-admin/agency/operators` | List/onboard existing Keycloak subjects. |
| GET/PATCH | `/api/v1/site-admin/agency/operators/{operatorId}` | Read/update own operator, excluding role. |
| POST | `/api/v1/site-admin/agency/operators/{operatorId}/availability` | Set account status. |
| POST | `/api/v1/site-admin/agency/operators/{operatorId}/archive` | Archive inactive operators. |
| POST | `/api/v1/site-admin/agency/operators/{operatorId}/restore` | Restore operators. |
