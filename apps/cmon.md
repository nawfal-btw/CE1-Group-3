# Application Server Design Guide

## Scope

The MVP includes operational incident coordination, assignments, resource/personnel administration, Keycloak authentication, and filtered operational views. System administration, coalition management are out of scope.

## Architecture

```text
HTTP -> handler -> application service -> domain -> repository -> PostgreSQL
```

- Transport authenticates, decodes/encodes HTTP, and maps application errors to HTTP responses.
- Application services authorize, coordinate repositories, define transaction boundaries, and convert application/domain DTOs.
- Domain code validates values, state transitions, and invariants. It has no HTTP, database, or identity-provider dependency.
- Repositories translate domain/application DTOs to database queries and rows. They never decide permissions.
- Dependencies point inward: transport imports application; application imports domain; repositories import domain; application owns repository interfaces.

Each layer has its own DTO. The caller converts to the next layer's DTO. Repositories alone convert domain objects to/from database rows.

| Layer | Request type | Response type |
|---|---|---|
| Transport | `{verb}{object}Request` | `{object}Response` |
| Application | `{Verb}{Object}Command` | `{Object}Result` |
| Domain | `{Verb}{Object}Domain` | `{Object}` |
| Repository | domain DTO | domain DTO |

## Authentication And Identity

Keycloak is the sole authentication authority.

- Clients send `Authorization: Bearer <access-token>` on every protected request.
- The Fyne client uses browser-based OAuth authorization-code flow with PKCE. It never receives a password.
- The API accepts no `X-Dev-User` or alternate authentication path.
- Middleware validates issuer, signing key, expiry, audience, subject, and exactly one recognised role.
- Invalid or malformed tokens return `401 Unauthorized`.
- The token subject equals `users.id`. A valid token without an active user record returns `403 Forbidden`.
- Keycloak owns subject and role. PostgreSQL owns agency membership and all mutable operational relationships.

The request identity contains subject ID, role, and agency ID only. Coalition membership, ownership, assignment state, crew membership, and visibility grants are loaded from PostgreSQL for each request.

Runtime configuration supplies the Keycloak issuer URL, JWKS URL, API audience, and client IDs. The exact values vary by environment; token behavior does not.

## Roles And Agencies

Each user has exactly one role.

| Role | Agency | MVP responsibility |
|---|---|---|
| Dispatcher | One EMS agency | Own and coordinate incidents; request resources. |
| Responder | One EMS agency | Respond to and complete assignments; work as vehicle crew. |
| Call-taker | One non-EMS call-taker agency | Read incidents and submit incident information. |
| Site administrator | One agency | Manage that agency's profile, resources, and personnel. |

Agencies may belong to multiple preconfigured, read-only coalitions. A shared coalition grants dispatcher read visibility of an incident. Coalition changes do not change access to existing incidents: visibility is based on the relationship at incident creation or involvement time.

Personnel and resources belong to one agency while active. 

## Authorization

Authorization is enforced in the application layer through one shared policy based on role. subjectID and agencyID are only filters at the repository layers for fetching information

- Handlers do not contain permission decisions.
- Policies receive identity, named action, command context, and loaded resource facts where needed.
- Policies return an action decision and, for reads, a generic visibility scope.
- Scope contains identity facts and recognised access bases; repositories translate scope to SQL joins/predicates.
- Repositories receive scope and filters, never HTTP requests, bearer tokens, or raw claims.
- Collection reads are always database-scoped. Loading then filtering in memory is forbidden.

### Lookup And Error Rules

| Situation | Result |
|---|---|
| Invalid/missing token | `401 Unauthorized` |
| Valid token, no active user | `403 Forbidden` |
| Resource absent or outside visibility scope | `404 Not Found` |
| Visible resource, action denied | `403 Forbidden` |
| Valid workflow command in invalid state | `409 Conflict` |
| Invalid request/filter | `400 Bad Request` |

### Access Bases

Policies may use these facts when constructing scope or deciding actions:

- Own agency.
- Shared coalition captured for the incident.
- Current or proposed incident ownership.
- Pending named ownership transfer.
- Resource allocation and accepted assignment.
- Active assignment crew membership.
- Global call-taker incident read access.

## Transactions, Audit, And Tests

- A use case changing multiple resources runs in one database transaction at the application-service boundary. All changes commit or all roll back.
- Persist one append-only audit record for every authorization-relevant incident action: ownership transfer, lifecycle transition, contribution decision, and assignment release.
- Unit-test policy decisions. Integration-test scoped SQL and atomic workflows against PostgreSQL.

## Operational Rule Configuration

Resource eligibility rules are JSON configuration outside compiled source. They may map incident types to resource types/capabilities. Missing rules add no eligibility restriction beyond visibility and availability. Configuration may be applied by restart/redeploy or runtime reload.

## Data Model Boundaries

Existing migrations are the baseline for agencies, users, resources, incidents, and assignments. Add forward-only migrations for coalition membership/history, incident ownership, ownership transfers, contributions and field decisions, crew membership, visibility history, and audit records. Do not rewrite applied migrations in deployed environments.

## Incident Design

### Ownership And Visibility

- Creating an incident requires a dispatcher. The authenticated dispatcher becomes `owner_user_id`; their agency becomes `owner_agency_id`.
- Only the current owner updates canonical incident fields, resolves, cancels, closes, or starts ownership transfer.
- Dispatchers can read incidents owned by their agency or a shared coalition agency, plus incidents they previously owned or are named to receive.
- Call-takers can read every incident.
- An external agency becomes involved when one of its resources is requested. A declined request revokes that request's visibility. Accepted/completed involvement remains visible for the incident lifetime.
- A responder is involved when named on an accepted assignment or registered in its active crew.

### Contributions

Contributions are the only non-owner mechanism for proposing canonical incident changes.

| Rule | Behavior |
|---|---|
| Who may submit | Call-takers, dispatchers with read visibility, and responders with an accepted assignment or active crew membership. |
| Content | Any mutable incident field: type, priority, description, and location fields. |
| Before review | Contributor may edit or cancel. |
| Review | Owner starts review, permanently locking the contribution. |
| Decision | Owner merges or rejects each proposed field independently. |
| Conflict | Owner sees canonical and proposed values, then explicitly chooses merge or reject. |
| Audit | Original content and all decisions persist permanently. |

### Ownership Transfer

- Current owner requests transfer to one named active dispatcher.
- Cross-agency recipient must belong to an agency with an accepted or active assignment on the incident.
- At most one transfer is pending.
- Proposed owner accepts or declines; initiating owner cancels.
- Pending transfer does not change authority. Acceptance atomically replaces both owner fields.
- Expiry is seven days. Decline, cancellation, and expiry leave ownership unchanged.

### Lifecycle

| From | Action | To | Effect |
|---|---|---|---|
| Open | First assignment accepted | In Progress | Acceptance and transition are atomic. |
| Open | Cancel | Cancelled | Cancel all active assignments atomically. |
| In Progress | Resolve | Resolved | Cancel all active assignments atomically. |
| In Progress | Cancel | Cancelled | Cancel all active assignments atomically. |
| Resolved | Close | Closed | All contribution fields must be merged or rejected. |
| Cancelled | Close | Closed | All contribution fields must be merged or rejected. |

Owners may patch and review contributions in Open, In Progress, Resolved, and Cancelled states. Contributors may submit/edit unlocked contributions in those states. Closed incidents are immutable.

## Resource, Personnel, And Assignment Design

### Resources

- A resource has agency, display name, canonical type, optional local type, availability, optional home location, and attributes.
- Administrative availability is `available` or `out_of_service`.
- Requested/accepted assignments make a resource operationally busy; assignment state is authoritative for busyness.
- Archiving prevents selection and new assignments. A resource with an active assignment cannot be archived.
- Restoring an archived resource makes it selectable only when administratively available.
- Site administrators administer only resources in their agency.

### Personnel

- Personnel have availability `available` or `unavailable` and an active/archive lifecycle.
- Archiving prevents new operational activity while retaining history. Restore does not restore past assignments or crew membership.
- Site administrators create, update, archive, and restore personnel in their own agency only.
- Role changes are performed in Keycloak, not through an API request body.

### Assignments

| State | Allowed transitions |
|---|---|
| Requested | Accept, reject, cancel |
| Accepted | Complete, cancel |
| Rejected, Cancelled, Completed | Terminal |

- One resource may have one active assignment (`requested` or `accepted`) at a time.
- Owner, call-takers, and responders with an accepted assignment on the incident may request another resource.
- Owner, requester, and assigned responder may cancel a non-terminal assignment.
- An active responder of the resource's agency accepts, rejects, or completes. The responder must be named on the assignment or an active crew member of that resource.
- Completing releases only that resource and does not change incident state.
- The responder on the vehicle client may add or remove additional active crew members for an accepted assignment.

## API

All collection endpoints apply scope first, then filters. Filters may narrow but never broaden visibility. Invalid filters return `400`. Valid empty results return `200` with an empty collection. Collections use bounded `limit` and opaque `cursor` pagination.

### Identity

| Method | Path | Purpose |
|---|---|---|
| GET | `/api/v1/me` | Return subject, role, agency, and agency name. |

### Operational Incidents

| Method | Path | Purpose |
|---|---|---|
| GET | `/api/v1/ops/incidents` | Scoped list. Filters: `status`, `agencyId`, `priority`, `type`, `limit`, `cursor`. Defaults to Open, In Progress, Cancelled. |
| POST | `/api/v1/ops/incidents` | Create Open incident; caller becomes owner. |
| GET | `/api/v1/ops/incidents/options` | Configured incident types and priorities. |
| GET | `/api/v1/ops/incidents/{incidentId}` | Scoped incident detail. |
| PATCH | `/api/v1/ops/incidents/{incidentId}` | Owner updates canonical fields. |
| POST | `/api/v1/ops/incidents/{incidentId}/resolve` | Resolve and release active assignments. |
| POST | `/api/v1/ops/incidents/{incidentId}/cancel` | Cancel and release active assignments. |
| POST | `/api/v1/ops/incidents/{incidentId}/close` | Close resolved/cancelled incident after review. |
| GET | `/api/v1/ops/incidents/{incidentId}/assignments` | Scoped incident assignments. Filters: `status`, `limit`, `cursor`. |
| POST | `/api/v1/ops/incidents/{incidentId}/assignments` | Request a resource. |

### Contributions And Ownership Transfer

| Method | Path | Purpose |
|---|---|---|
| GET/POST | `/api/v1/ops/incidents/{incidentId}/contributions` | List visible contributions or submit one. |
| GET/PATCH | `/api/v1/ops/incidents/{incidentId}/contributions/{contributionId}` | Read or edit an unlocked own contribution. |
| POST | `/api/v1/ops/incidents/{incidentId}/contributions/{contributionId}/cancel` | Cancel unlocked own contribution. |
| POST | `/api/v1/ops/incidents/{incidentId}/contributions/{contributionId}/review` | Owner starts review and locks contribution. |
| POST | `/api/v1/ops/incidents/{incidentId}/contributions/{contributionId}/fields/{fieldName}/merge` | Owner merges a field. |
| POST | `/api/v1/ops/incidents/{incidentId}/contributions/{contributionId}/fields/{fieldName}/reject` | Owner rejects a field. |
| GET/POST | `/api/v1/ops/incidents/{incidentId}/ownership-transfer` | Read pending transfer or create one. |
| POST | `/api/v1/ops/incidents/{incidentId}/ownership-transfer/accept` | Proposed owner accepts. |
| POST | `/api/v1/ops/incidents/{incidentId}/ownership-transfer/decline` | Proposed owner declines. |
| POST | `/api/v1/ops/incidents/{incidentId}/ownership-transfer/cancel` | Initiator cancels. |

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
| POST | `/api/v1/ops/assignments/{assignmentId}/crew/{userId}/leave` | End crew membership. |

### Operational Reference Views

| Method | Path | Purpose |
|---|---|---|
| GET | `/api/v1/ops/agencies` | Scoped agencies. Filters: `coalitionId`, `branch`, `limit`, `cursor`. |
| GET | `/api/v1/ops/agencies/{agencyId}` | Scoped agency detail. |
| GET | `/api/v1/ops/agencies/{agencyId}/resources` | Scoped agency resources. |
| GET | `/api/v1/ops/agencies/{agencyId}/personnel` | Scoped agency personnel. |
| GET | `/api/v1/ops/resources` | Scoped resources. Filters: `agencyId`, `type`, `status`, `incidentId`, `limit`, `cursor`. |
| GET | `/api/v1/ops/resources/{resourceId}` | Scoped resource detail. |
| GET | `/api/v1/ops/resources/{resourceId}/assignments` | Scoped resource history. |
| GET | `/api/v1/ops/personnel` | Scoped personnel. Filters: `agencyId`, `role`, `availability`, `limit`, `cursor`. |
| GET | `/api/v1/ops/personnel/{userId}` | Scoped personnel detail. |
| GET | `/api/v1/ops/personnel/{userId}/assignments` | Scoped personnel assignment history. |

### Site Administration

| Method | Path | Purpose |
|---|---|---|
| GET/PATCH | `/api/v1/site-admin/agency` | Read/update own agency profile. |
| GET/POST | `/api/v1/site-admin/agency/resources` | List/onboard own-agency resources. |
| GET/PATCH | `/api/v1/site-admin/agency/resources/{resourceId}` | Read/update own resource. |
| POST | `/api/v1/site-admin/agency/resources/{resourceId}/availability` | Set availability. |
| POST | `/api/v1/site-admin/agency/resources/{resourceId}/archive` | Archive inactive resource. |
| POST | `/api/v1/site-admin/agency/resources/{resourceId}/restore` | Restore resource. |
| GET/POST | `/api/v1/site-admin/agency/personnel` | List/onboard existing Keycloak subjects. |
| GET/PATCH | `/api/v1/site-admin/agency/personnel/{userId}` | Read/update own personnel, excluding role. |
| POST | `/api/v1/site-admin/agency/personnel/{userId}/availability` | Set availability. |
| POST | `/api/v1/site-admin/agency/personnel/{userId}/archive` | Archive inactive personnel. |
| POST | `/api/v1/site-admin/agency/personnel/{userId}/restore` | Restore personnel. |
