# Migrations

This directory contains immutable `golang-migrate` schema versions. Every shared schema change has paired `up` and `down` SQL files; application queries do not belong here.

## Rules
- File names: `NNNNNN_description.up.sql` and `NNNNNN_description.down.sql` (e.g. `000002_create_resources.up.sql`).
- Never edit a migration that has already been merged; add a new numbered one instead.
- `down` must exactly undo `up`.
- Tables must match the GORM row structs in `internal/repository/postgres/`.

## Current versions
| Version | What it does |
|---|---|
| 000001 | Creates the `incidents` table |
| 000002 | Creates the `agencies` table |
| 000003 | Creates the `resources` table (each resource belongs to an agency) |
| 000004 | Creates the `assignments` table (requests to send a resource to an incident; at most one active assignment per resource) |
| 000005 | `incidents.created_at_utc` defaults to the insert time |
| 000006 | Creates the `users` table (no roles: they come from the identity provider) and links assignments to it |
