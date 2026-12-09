# Emergency Coordination API

Start the local API, Keycloak, and PostgreSQL stack:

```sh
docker compose up --build
```

The services are available at:

- API: `http://localhost:4000`
- Keycloak: `http://localhost:8080` (`admin` / `admin`)
- PostgreSQL: `localhost:5432` (`emergency` / `emergency`)

The realm includes development users for each API role. Each password matches its username:

- `dispatcher`
- `responder`
- `calltaker`
- `siteadmin`

Obtain a dispatcher token with:

```sh
curl -X POST http://localhost:8080/realms/emergency/protocol/openid-connect/token \
  -H 'Content-Type: application/x-www-form-urlencoded' \
  -d client_id=emergency-api \
  -d username=dispatcher \
  -d password=dispatcher \
  -d grant_type=password
```

Database migrations and development seed data are applied automatically. To recreate the stack and all local data, run `docker compose down -v` before starting it again.
