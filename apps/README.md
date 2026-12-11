# Emergency Coordination API

Start the local API, Keycloak, and PostgreSQL stack:

```sh
docker compose up --build
```

The services are available at:

- API: `http://localhost:4000`
- Keycloak: `http://localhost:8080` (`admin` / `admin`)
- PostgreSQL: `localhost:5432` (`emergency` / `emergency`)

The Keycloak realm and client configuration is imported from `keycloak/config`. Users are not
seeded and must be provisioned through Keycloak.

Database migrations and development seed data are applied automatically. To recreate the stack
and all local data, run `docker compose down -v` before starting it again.
