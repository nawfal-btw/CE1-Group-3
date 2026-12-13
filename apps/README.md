# Emergency Coordination API

Start the local API, Keycloak, and PostgreSQL stack:

```sh
docker compose up --build
```

The services are available at:

- API: `http://localhost:4000`
- Keycloak: `http://localhost:8080` (`admin` / `admin`)
- PostgreSQL: `localhost:5432` (`emergency` / `emergency`)

The Keycloak realm and client configuration is imported from `keycloak/config`. It includes the
four development accounts that match the users in `db/seed.sql` (same IDs, password `password`):
`dispatcher`, `responder`, `calltaker` and `siteadmin`. The realm is only imported when Keycloak
creates it, so after changing the realm file run `docker compose down -v` to start from scratch.

Database migrations and development seed data are applied automatically. To recreate the stack
and all local data, run `docker compose down -v` before starting it again.
