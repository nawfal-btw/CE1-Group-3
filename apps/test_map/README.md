# GPS live test map

Small Vite app to exercise `POST /api/v1/ops/locations`, `GET /api/v1/ops/locations`, and the SSE stream against the local API.

## Prerequisites

- API + Keycloak running (`docker compose up` in `apps/`)
- API on `http://localhost:4000`
- Keycloak on `http://localhost:8080`

## Run

```sh
cd apps/test_map
npm install
npm run dev
```

Open `http://localhost:5174`.

Default login: `dispatcher` / `dispatcher`.

## Behaviour

1. Login obtains a Keycloak access token.
2. After login, every **5s** the app:
   - reads `navigator.geolocation`
   - runs a vehicle drive step (~**100m** forward with light steering)
   - `POST`s the resulting lat/lng
3. **Open map** loads OpenStreetMap (Leaflet), seeds markers from `GET /locations`, draws the drive path, and listens to `/locations/stream`.


