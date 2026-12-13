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

Collection endpoints return at most `limit` items (default `50`; where validated, range is `1` to
`100`) and a `nextCursor`. Supply that value as `cursor` to fetch the next page. Repeated query
parameters and comma-separated values are both accepted for multi-value filters, such as
`status=open&status=in_progress` or `status=open,in_progress`.

## JSON schemas

### Agency

```json
{
  "id": "uuid",
  "name": "string",
  "description": "string or null",
  "agencyType": "string",
  "coalitions": [{ "id": "uuid", "name": "string" }]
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

### Resource

`attributes` is arbitrary valid JSON supplied by the client.

```json
{
  "id": "uuid",
  "agencyId": "uuid",
  "displayName": "string",
  "canonicalType": "string",
  "availability": "string",
  "operationalStatus": "string",
  "mannedByUserId": "uuid or null",
  "attributes": {},
  "createdAtUtc": "RFC3339 timestamp",
  "updatedAtUtc": "RFC3339 timestamp"
}
```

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

### Assignment crew member

```json
{
  "userId": "uuid",
  "addedByUserId": "uuid",
  "joinedAtUtc": "RFC3339 timestamp",
  "leftAtUtc": "RFC3339 timestamp or null",
  "removedByUserId": "uuid or null"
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
  "agencyID": "uuid",
  "agencyCoalitions": [{ "coalitionName": "string", "coalitionID": "uuid" }]
}
```

### `GET /opt/incident`

Response `200`:

```json
{ "types": ["string"], "priorities": ["string"] }
```

## Incidents

### `GET /ops/incidents`

Query parameters: `status` (multi-value, defaults to `open`, `in_progress`, and `cancelled`),
`agencyId` (UUID), `priority` (multi-value), `type` (multi-value), `limit` (integer, default
`50`), and `cursor` (string).

Response `200`:

```json
{ "incidents": ["Incident"], "nextCursor": "string or null" }
```

### `POST /ops/incidents`

Request:

```json
{
  "ownerUserId": "uuid",
  "type": "string",
  "priority": "string",
  "description": "string or null",
  "location": {
    "latitude": "number or null",
    "longitude": "number or null",
    "address": "string or null",
    "locationDescription": "string or null"
  },
}
```

Response `201`: `Incident`.

### `GET /ops/incidents/{incidentID}`

`incidentID` must be a UUID. Response `200`: `Incident`.

### `PATCH /ops/incidents/{incidentID}`

`incidentID` must be a UUID. Every request property is optional. The fields within `location` are
also independently optional.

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

`POST /ops/incidents/{incidentID}/resolve`, `POST /ops/incidents/{incidentID}/cancel`, and
`POST /ops/incidents/{incidentID}/close` accept no JSON body. `incidentID` must be a UUID.

Response `200`: `Incident`.

## Assignments

### `GET /ops/assignments`

Query parameters: `incidentId` (UUID), `resourceId` (UUID), `agencyId` (UUID), `status`
(multi-value, defaults to `requested` and `accepted`), `limit` (integer, `1`-`100`, default `50`),

Response `200`:

```json
{ "assignments": ["Assignment"], "nextCursor": "string or null" }
```

### `GET /ops/incidents/{incidentID}/assignments`

Query parameters: `resourceId` (UUID), `agencyId` (UUID), `status` (multi-value, defaults to
`requested` and `accepted`), `limit`, and `cursor`, with the same rules as the assignment list.
The incident is fixed by the path. Response `200`: assignment list envelope.

### `POST /ops/incidents/{incidentID}/assignments`

Request:

```json
{ "resourceId": "uuid", "requestNote": "string or null" }
```

Response `201`: `Assignment`.

### `GET /ops/assignments/{assignmentId}`

Response `200`: `Assignment`.

### `POST /ops/assignments/{assignmentId}/accept`

Request (JSON body required; `eta` may be omitted or null):

```json
{ "eta": "RFC3339 timestamp or null" }
```

Response `200`: `Assignment`.

### Assignment transitions

`POST /ops/assignments/{assignmentId}/reject`, `POST /ops/assignments/{assignmentId}/cancel`, and
`POST /ops/assignments/{assignmentId}/complete` accept no JSON body. `assignmentId` must be a UUID.

Response `200`: `Assignment`.

### `GET /ops/resources/{resourceId}/assignments`

Query parameters: `incidentId` (UUID), `agencyId` (UUID), `status` (multi-value, defaults to
`requested` and `accepted`), `limit`, and `cursor`, with the same rules as the assignment list.
The resource is fixed by the path. Response `200`: assignment list envelope.

### `GET /ops/assignments/{assignmentId}/crew`

Query parameters: `limit` (integer, `1`-`100`, default `50`) and `cursor` (string).

Response `200`:

```json
{ "crew": ["Assignment crew member"], "nextCursor": "string or null" }
```

### `POST /ops/assignments/{assignmentId}/crew`

Request:

```json
{ "userId": "uuid" }
```

Response `201`: `Assignment crew member`.

### `DELETE /ops/assignments/{assignmentId}/crew/{userId}`

Both path values must be UUIDs. Response `200`: `Assignment crew member`.

## Operational agencies, resources, and operators

### `GET /ops/agencies`

Query parameters: `coalitionId` (UUID), `agency_type` (string), `limit` (integer, `1`-`100`,

Response `200`:

```json
{ "agencies": ["Agency"], "nextCursor": "string or null" }
```

### `GET /ops/agencies/{agencyId}`

Response `200`: `Agency`.

### `GET /ops/agencies/{agencyId}/resources`

Query parameters: `type` (multi-value), `agencyId` (UUID), `incidentId` (UUID), `availability`
(string), `limit` (integer, default `50`), and `cursor` (string). The path agency constrains the
result. Response `200`:

```json
{ "resources": ["Resource"], "nextCursor": "string or null" }
```

### `GET /ops/agencies/{agencyId}/operators`

Query parameters: `limit` (integer, `1`-`100`, default `50`) and `cursor` (string). Response
`200`:

```json
{ "operators": ["Operator"], "nextCursor": "string or null" }
```

### `GET /ops/resources`

Query parameters: `type` (multi-value), `agencyId` (UUID), `incidentId` (UUID), `availability`
(string), `limit` (integer, default `50`), and `cursor` (string). Response `200`: resource list

### `GET /ops/resources/{resourceId}`

Response `200`: `Resource`.

### Resource manning

`PUT /ops/resources/{resourceId}/manning` and `DELETE /ops/resources/{resourceId}/manning`
accept no JSON body. Response `200`: `Resource`.

### `GET /ops/operators`

Query parameters: `role` (multi-value), `agencyId` (UUID), `availability` (string), `limit`
(integer, `1`-`100`, default `50`), and `cursor` (string). Response `200`: operator list envelope.

### `GET /ops/operators/{operatorId}`

Response `200`: `Operator`.

### `GET /ops/operators/{operatorId}/activeAssignment`

Response `200`: `Assignment`.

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

### `GET /site-admin/agency/resources`

Query parameters: `includeArchived` (boolean, default `false`), `limit` (integer, `1`-`100`,
default `50`), and `cursor` (string).

Response `200`:

```json
{ "resources": ["Resource"], "nextCursor": "string or null" }
```

### `POST /site-admin/agency/resources`

Request:

```json
{
  "displayName": "string",
  "canonicalType": "string",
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

Query parameters: `includeArchived` (boolean, default `false`), `limit` (integer, `1`-`100`,
default `50`), and `cursor` (string).

Response `200`:

```json
{ "operators": ["Operator"], "nextCursor": "string or null" }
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
