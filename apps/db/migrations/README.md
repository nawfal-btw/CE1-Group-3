# Migrations

This directory contains immutable `golang-migrate` schema versions. Every shared schema change has paired `up` and `down` SQL files; application queries do not belong here.

## Rules
- File names: `NNNNNN_description.up.sql` and `NNNNNN_description.down.sql`.
- Never edit a migration that has already been merged; add a new numbered one instead.
- `down` must exactly undo `up`.

## Current versions
| Version | What it does |
|---|---|
| 000001 | Creates the `incidents` table |
| 000002 | Creates `agencies` (police / fire / health) + seed rows |
| 000003 | Creates `responders`, `vehicles`, and `vehicle_crew` |

## Fresh database (after squash)

If you previously applied the old 000002–000006 chain, reset once:

```bash
docker compose down -v
docker compose up -d
migrate -path db/migrations -database "$DEATHSTAR_DB_DSN" up
psql "$DEATHSTAR_DB_DSN" -f db/seed/dev_fake_data.sql
```
