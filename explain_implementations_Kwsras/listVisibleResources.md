# listVisibleResources

Endpoint: `GET /api/v1/ops/resources`  
File: `apps/internal/transport/http/resources.go`

## 1. Response structure (HTTP)

What we did in the HTTP layer:

- Defined `resourceListResponse`.
- It returns **two lists**:
  - a list of vehicles (`vehicles`)
  - a list of responders (`responders`)

### `resourceListResponse`

- `vehicles`: array of `vehicleResponse`
- `responders`: array of `responderResponse`

### `vehicleResponse`

- vehicle fields from the database (`id`, `agencyId`, `name`, `available`, …)
- `handlersAssigned`: list of responders who handle it **in general**
- `handlersNow`: list of responders who handle it **right now**

### `responderResponse`

- responder fields from the database (`id`, `agencyId`, `name`, `available`, `rank`, …)
- `assignedVehicles`: list of vehicles they belong to **in general**
- `currentVehicles`: list of vehicles they handle **right now**

### Summary

```text
resourceListResponse
  ├── vehicles[]          → vehicleResponse
  │     ├── vehicle fields (DB)
  │     ├── handlersAssigned[]   → small responder ref (id, name, rank)
  │     └── handlersNow[]        → small responder ref (id, name, rank)
  └── responders[]        → responderResponse
        ├── responder fields (DB)
        ├── assignedVehicles[]   → small vehicle ref (id, name)
        └── currentVehicles[]    → small vehicle ref (id, name)
```

We do **not** return the `vehicle_crew` table as-is.  
The repository reads it and fills these lists inside each vehicle/responder.

## 2. Handler → service (application)

```text
listVisibleResources (HTTP handler)
  → ResourceService.ListVisibleResources (application)
```

File: `apps/internal/application/resources.go`

What the service does:

1. Receives `identity` from the handler (already taken from request context).
2. Checks authorization: if `identity.AgencyID` is missing (`uuid.Nil`) → deny (`ErrUnauthorized`).
3. If OK → calls the repository:

```text
ListVisibleByAgency(ctx, identity.AgencyID)
```

4. Calls the repository with that `AgencyID`.
5. Gets the answer back as **domain** types (`ListVisibleResourcesResult`).
6. Returns that domain result to the HTTP handler.
7. The HTTP handler maps domain → `resourceListResponse` → JSON.

So: service calls repository → repository answers using **domain structures**.

## 3. Domain structure

File: `apps/internal/domain/resources.go`

Domain = the language of the answer inside the app (not HTTP JSON, not SQL rows).

```text
ListVisibleResourcesResult
  ├── Vehicles[]     → Vehicle
  └── Responders[]   → Responder
```

### Shared core (`ResourceCore`)

Used by both vehicle and responder:

- `ID`, `AgencyID`, `Name`
- `Available`, `OnIncident`, `CurrentIncidentID`
- `Latitude`, `Longitude`
- `Archived`, `Age`

### `Vehicle`

- `ResourceCore`
- `Brand`
- `HandlersAssigned[]` → `ResponderRef` (`ID`, `Name`, `Rank`)
- `HandlersNow[]` → `ResponderRef`

### `Responder`

- `ResourceCore`
- `Rank`
- `AssignedVehicles[]` → `VehicleRef` (`ID`, `Name`)
- `CurrentVehicles[]` → `VehicleRef`

## 4. Database (resources part)

Tables used for this endpoint:

### `vehicles`

Examples of columns: `id`, `agency_id`, `name`, `brand`, `age`, `available`, `on_incident`, `current_incident_id`, `latitude`, `longitude`, `archived`

### `responders`

Examples of columns: `id`, `agency_id`, `name`, `age`, `rank`, `available`, `on_incident`, `current_incident_id`, `latitude`, `longitude`, `archived`

### `vehicle_crew`

Link table (many-to-many):

- `vehicle_id`
- `responder_id`
- `is_current` → `true` means handling **now** (feeds `HandlersNow` / `CurrentVehicles`)

The repository:

1. loads vehicles for the agency
2. loads responders for the agency
3. loads `vehicle_crew` for the agency
4. fills the domain lists (`HandlersAssigned`, `HandlersNow`, …)
5. returns `ListVisibleResourcesResult`
