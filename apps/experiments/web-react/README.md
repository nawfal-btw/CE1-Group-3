# Experimental React web client (archived)

Paula's first web client (React + Vite), kept for reference. The group's UI is
Rasmus's desktop app in `apps/desktop`; this folder is **not** maintained.

It was written against the API as it was on 2026-12-06 (commit `c470961`):
a development login with the `X-Dev-User` header, `/api/v1/ops/incidents/options`,
and the `dispatcher` / `operator` roles. The current API uses Keycloak bearer tokens
and different routes, so this client does not work against it without changes.

Useful as a reference for: per-role buttons, validation errors shown as a list,
and the assignment workflow (request, accept, reject, cancel, complete).
