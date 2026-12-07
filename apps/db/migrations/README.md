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
| 000004 | Creates the `allocations` table (links resources to incidents; one active allocation per resource) |
| 000005 | `incidents.created_at_utc` defaults to the insert time |

| 000006 | Creates the separate auth schema: identities, one-time login transactions and sessions |

Migration 000006 preserves the isolated authentication DDL and requires schema/table creation privileges. No extra PostgreSQL extensions are required on PostgreSQL 17; gen_random_uuid() used by existing migrations is built in. Its down migration drops only its three tables and schema, without CASCADE. Existing migrations remain immutable.

Local integration database and golang-migrate commands: [infra/app/README.md](../../../infra/app/README.md). Apply numbered migrations only; do not separately apply infra/auth/persistence/schema.sql to the same database.
