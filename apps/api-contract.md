# API Contract

Base path: `/api/v1`.

All routes require `Authorization: Bearer <Keycloak access token>`. Successful responses and
errors use `Content-Type: application/json`. UUID values are JSON strings. Timestamps are RFC
3339 UTC timestamp strings. `null` is emitted for nullable response fields.

Request JSON rejects unknown properties. For `PATCH` bodies, an omitted property leaves the value
unchanged; a property set to `null` clears it where the underlying field permits null.

## Common responses

All error responses have this shape:

```json
{ "error": "human-readable message" }
```

| Status | Meaning |
| --- | --- |
| `400` | Invalid JSON, invalid path/query value, or invalid input |
| `401` | Missing or invalid bearer token: `{ "error": "authentication required" }` |
| `403` | Authenticated user is not permitted to perform the operation |
| `404` | Requested entity does not exist or is not visible to the caller |
| `409` | Invalid incident or assignment state transition |
| `500` | Unexpected server error: `{ "error": "Internal Server Error" }` |

Collection endpoints return all matching records. Repeated query parameters and comma-separated
values are both accepted for multi-value filters, such as
`status=open&status=in_progress` or `status=open,in_progress`.

## JSON schemas

### Agency

```json
{
  "id": "uuid",
  "name": "string",
  "description": "string or null",
  "agencyType": "string"
}
```

`agencyType` is one of `fire`, `ems`, `police`, `rescue`, `dispatch`; any other value is `400`.

### Audit event

One recorded change (FR-4.4). `changes` lists the touched fields as `{ "field": { "from": ..., "to": ... } }`;
`from` is `null` for a creation. `actorUserId`/`actorName` are `null` when the actor is unknown.

```json
{
  "id": 42,
  "entityType": "incident | assignment | resource | operator | agency",
  "entityId": "uuid",
  "actorUserId": "uuid or null",
  "actorName": "string or null",
  "action": "created | edited | in_progress | resolved | cancelled | closed | requested | accepted | rejected | completed | freed | manned | unmanned | archived | restored",
  "changes": { "priority": { "from": "medium", "to": "high" } },
  "occurredAtUtc": "RFC3339 timestamp"
}
```

### Operator

```json
{
  "id": "uuid",
  "name": "string",
  "role": "string",
  "agencyId": "uuid",
  "availability": "string"
}
```

### Resource catalogue entry

```json
{
  "id": "uuid",
  "agencyId": "uuid",
  "agencyName": "string",
  "displayName": "string",
  "canonicalType": "string",
  "availability": "string",
  "operationalStatus": "string",
  "isManned": true,
  "location": { "latitude": 0, "longitude": 0, "recordedAtUtc": "timestamp" }
}
```

`location` is the resource's last reported position, or `null` if none was reported.

### Agency resource

Own-agency operational and site-administration resource responses additionally contain
`mannedByUserId`, `attributes`, `createdAtUtc`, and `updatedAtUtc`. Those fields are never part
of a resource catalogue entry.

### Incident

```json
{
  "id": "uuid",
  "ownerUserId": "uuid",
  "ownerAgencyId": "uuid",
  "createdByUserId": "uuid",
  "status": "string",
  "type": "string",
  "priority": "string",
  "description": "string or null",
  "location": {
    "latitude": "number or null",
    "longitude": "number or null",
    "address": "string or null",
    "locationDescription": "string or null"
  },
  "createdAtUtc": "RFC3339 timestamp",
  "updatedAtUtc": "RFC3339 timestamp",
  "resolvedAtUtc": "RFC3339 timestamp or null",
  "cancelledAtUtc": "RFC3339 timestamp or null",
  "closedAtUtc": "RFC3339 timestamp or null",
  "version": 1
}
```

### Assignment

```json
{
  "id": "uuid",
  "incidentId": "uuid",
  "resourceId": "uuid",
  "resourceAgencyId": "uuid",
  "status": "string",
  "requestedByUserId": "uuid",
  "requestedAtUtc": "RFC3339 timestamp",
  "acceptedByUserId": "uuid or null",
  "acceptedAtUtc": "RFC3339 timestamp or null",
  "rejectedByUserId": "uuid or null",
  "rejectedAtUtc": "RFC3339 timestamp or null",
  "cancelledByUserId": "uuid or null",
  "cancelledAtUtc": "RFC3339 timestamp or null",
  "completedByUserId": "uuid or null",
  "completedAtUtc": "RFC3339 timestamp or null",
  "freedByUserId": "uuid or null",
  "freedAtUtc": "RFC3339 timestamp or null",
  "etaUtc": "RFC3339 timestamp or null",
  "requestNote": "string or null"
}
```

## Identity and options

### `GET /me`

Response `200`:

```json
{
  "userName": "string",
  "userID": "uuid",
  "role": "string",
  "agencyName": "string",
  "agencyID": "uuid"
}
```

### `GET /opt/incident`

Response `200`:

```json
{
  "types": [
    {
      "code": "FIR/STR/BLD",
      "name": "Building fire",
      "level": 3,
      "parentCode": "FIR/STR",
      "defaultPriority": "critical",
      "eidoCommonCode": "FSTRU"
    }
  ],
  "priorities": ["low", "medium", "high", "critical"]
}
```

`types` is the incident type catalogue (levels 1-3, active types only, ordered by level and
sort order). `defaultPriority` and `eidoCommonCode` are set only on level 3. `priorities` are in
severity order, low to critical.

### `GET /opt/resource`

Response `200`:

```json
{ "types": [{ "code": "MED/AMB/EMG", "name": "Emergency ambulance", "level": 3, "parentCode": "MED/AMB" }] }
```

The resource type catalogue (levels 1-3, active types only, ordered by level and sort order).

## Incidents

### `GET /ops/incidents`

Query parameters: `status` (multi-value, defaults to `open`, `in_progress`, and `cancelled`),
`agencyId` (UUID), `priority` (multi-value), and `type` (multi-value).

Response `200`:

```json
{ "incidents": ["Incident"] }
```

### `GET /ops/incidents/created`

The incidents the caller created (a call-taker's own calls), newest first. Same response as above.

### `GET /ops/incidents/assigned`

The incidents the caller has accepted an assignment for, current and past (a responder's history). Same response as above.

### `POST /ops/incidents`

Request:

```json
{
  "ownerUserId": "uuid",
  "type": "level-3 incident type code",
  "priority": "string or omitted",
  "description": "string or null",
  "location": {
    "latitude": "number or null",
    "longitude": "number or null",
    "address": "string or null",
    "locationDescription": "string or null"
  },
}
```

`type` must be an active level-3 code from `GET /opt/incident`, otherwise `400`. `priority` is
optional: when omitted or empty, the type's `defaultPriority` is stored.

Response `201`: `Incident`.

### Incident visibility

`GET /ops/incidents/{incidentID}`, `GET /ops/incidents/{incidentID}/assignments`,
`GET /ops/incidents/{incidentID}/history` and `GET /ops/assignments/{assignmentId}` answer only users
who take part in the incident: its owner, its creator, and responders who accepted one of its
assignments or man a resource requested for it. For anyone else the response is `404`, the same as
for an unknown incident, so the API does not reveal whether an incident exists.

### `GET /ops/incidents/{incidentID}`

`incidentID` must be a UUID. Response `200`: `Incident`.

### `PATCH /ops/incidents/{incidentID}`

`incidentID` must be a UUID. Every request property is optional. The fields within `location` are
also independently optional. `type` must be an active level-3 code; changing it does not change
the priority.

```json
{
  "type": "string or null",
  "priority": "string or null",
  "description": "string or null",
  "location": {
    "latitude": "number or null",
    "longitude": "number or null",
    "address": "string or null",
    "locationDescription": "string or null"
  },
}
```

Response `200`: `Incident`.

### Incident transitions

`POST /ops/incidents/{incidentId}/transition` accepts an action body. `incidentId` must be a UUID.

```json
{ "action": "resolve" }
```

Allowed public actions are `resolve`, `cancel`, and `close`. `start` is internal to assignment
acceptance and is rejected if supplied by a client.

Response `200`: `Incident`.

### `GET /ops/incidents/{incidentID}/history`

`incidentID` must be a UUID. Returns the changes of the incident and of all its assignments, oldest
first. Only users who take part in the incident may read it: its owner, its creator, and responders
who accepted one of its assignments or man a resource requested for it. For anyone else, and for an
unknown incident, the response is `404`, so the endpoint does not reveal whether an incident exists.

Response `200`: `{ "events": [AuditEvent] }`.

## Assignments

### `GET /ops/assignments`

Query parameters: `incidentId` (UUID), `resourceId` (UUID), `agencyId` (UUID), and `status`
(multi-value, defaults to `requested` and `accepted`).

Response `200`:

```json
{ "assignments": ["Assignment"] }
```

### `GET /ops/incidents/{incidentID}/assignments`

Query parameters: `resourceId` (UUID), `agencyId` (UUID), `status` (multi-value, defaults to
`requested` and `accepted`).
The incident is fixed by the path. Response `200`: assignment list envelope.

### `POST /ops/incidents/{incidentID}/assignments`

Request:

```json
{ "resourceId": "uuid", "requestNote": "string or null" }
```

Response `201`: `Assignment`.

### `GET /ops/assignments/{assignmentId}`

Response `200`: `Assignment`.

### Assignment transitions

`POST /ops/assignments/{assignmentId}/transition` accepts an action body. `assignmentId` must be a UUID.

```json
{ "action": "accept" }
```

Allowed actions are `accept`, `reject`, `cancel`, and `complete`.

Response `200`: `Assignment`.


## Operational resource catalogue and dispatcher directory





### `GET /ops/resources`

Dispatcher-only all-agency catalogue. Response `200` contains only resource and agency identity, display name, canonical type, availability, operational status, and `isManned`; it never contains attributes, timestamps, assignments, or a manning user identity.

### `GET /ops/resources/{resourceId}`

Dispatcher-only all-agency resource catalogue entry.

### `GET /ops/resources/mine`

The resource catalogue entry of the vehicle the caller is currently manning; `404` when it mans none.

### Resource manning

`PUT /ops/resources/{resourceId}/manning` and `DELETE /ops/resources/{resourceId}/manning`
accept no JSON body. Response `200`: `Agency resource`.


### `GET /ops/dispatchers`

Call-taker-only all-agency dispatcher directory for incident owner selection. Response `200`:

```json
{ "dispatchers": [{ "id": "uuid", "name": "string", "agencyId": "uuid", "agencyName": "string" }] }
```

No availability, assignments, resources, archive, or site-administration data is returned.



## Site administration

### `GET /site-admin/agency`

Response `200`: `Agency`.

### `PATCH /site-admin/agency`

All properties are optional.

```json
{
  "name": "string or null",
  "description": "string or null",
  "agencyType": "string or null"
}
```

Response `200`: `Agency`.

### `GET /site-admin/agency/history`

Changes to the administrator's own agency profile, its resources (including manning) and its
operators, oldest first.

Response `200`: `{ "events": [AuditEvent] }`.

### `GET /site-admin/agency/resources`

Query parameters: `includeArchived` (boolean, default `false`).

Response `200`:

```json
{ "resources": ["Agency resource"] }
```

### `POST /site-admin/agency/resources`

Request:

```json
{
  "displayName": "string",
  "canonicalType": "level-3 resource type code from GET /opt/resource",
  "isOperational": true,
  "attributes": {}
}
```

Response `201`: `Resource`.

### `GET /site-admin/agency/resources/{resourceId}`

Response `200`: `Resource`.

### `PATCH /site-admin/agency/resources/{resourceId}`

All properties are optional; `attributes` is arbitrary JSON or null.

```json
{
  "displayName": "string or null",
  "canonicalType": "string or null",
  "isOperational": "boolean or null",
  "attributes": "any JSON value or null"
}
```

Response `200`: `Resource`.

### `POST /site-admin/agency/resources/{resourceId}/operational-status`

Request:

```json
{ "isOperational": true }
```

Response `200`: `Resource`.

### Resource archive actions

`POST /site-admin/agency/resources/{resourceId}/archive` and
`POST /site-admin/agency/resources/{resourceId}/restore` accept no JSON body. Response `200`:
`Resource`.

### `GET /site-admin/agency/operators`

Query parameters: `includeArchived` (boolean, default `false`).

Response `200`:

```json
{ "operators": ["Operator"] }
```

### `POST /site-admin/agency/operators`

Request:

```json
{ "username": "string", "pin": "string", "name": "string", "role": "string" }
```

Response `201`: `Operator`.

### `GET /site-admin/agency/operators/{operatorId}`

Response `200`: `Operator`.

### `PATCH /site-admin/agency/operators/{operatorId}`

Request:

```json
{ "name": "string or null" }
```

Response `200`: `Operator`.

### Operator archive actions

`POST /site-admin/agency/operators/{operatorId}/archive` and
`POST /site-admin/agency/operators/{operatorId}/restore` accept no JSON body. Response `200`:
`Operator`.
