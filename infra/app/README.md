# Local Paula integration PostgreSQL

Development-only application database for the integration/paula-auth prototype.
Run the commands below from the integration repository root. P3 now wires authentication into the application; this document covers its shared database. See [application startup](../../apps/README.md).

| Item | Value |
| --- | --- |
| Compose project / service | ce1-paula-app / postgres |
| Container | ce1-paula-app-postgres |
| Image | postgres:17.11-bookworm |
| Host endpoint | 127.0.0.1:55433 |
| Database / local owner | ce1_paula_app / ce1_paula_app |
| Persistent volume | ce1-paula-app-postgres-data |
| Compose network | ce1-paula-app_default |
| Private settings | infra/app/local/postgres.env |
| Migration CLI | migrate/migrate:v4.19.1, temporary container |

Keycloak keeps its independent ce1-auth-local_postgres_data volume and database.
The ce1_auth_test fixture remains separate on port 55432. Never substitute either
database or its volume here. Do not run authdev or fixture-writing tests against
this persistent application database.

## Private settings and startup

The existing ignored postgres.env was generated with a random password and
restricted directory ACLs. Do not overwrite it. On a different machine, create
a protected local directory, use .env.example as a reference and supply a new
random POSTGRES_PASSWORD privately. The blank example deliberately fails startup.
No password is present in tracked files; never print resolved Compose config.
Changing this file does not rotate the password of an initialized database.

Check Docker Desktop and resource/port ownership before first provisioning.
Do not reuse a preexisting container or volume with unknown ownership.

~~~powershell
docker compose --env-file infra/app/local/postgres.env -p ce1-paula-app -f infra/app/compose.yaml config --quiet
docker compose --env-file infra/app/local/postgres.env -p ce1-paula-app -f infra/app/compose.yaml up -d --pull never --wait --wait-timeout 120 postgres
docker compose --env-file infra/app/local/postgres.env -p ce1-paula-app -f infra/app/compose.yaml ps
~~~

PostgreSQL is loopback-only and has a persistent named volume. Stopping the Go
application does not stop the database. No incidents were inserted for setup
verification, and no restart-with-incident-data test has been claimed.

## Numbered migrations

Use only apps/db/migrations with golang-migrate. Versions 000001 through 000005
are Paula's unchanged schema; 000006 adds auth.identities, auth.login_transactions
and auth.sessions. Do not separately apply infra/auth/persistence/schema.sql,
use AutoMigrate, edit old migrations, force versions or automatically reset data.

After verifying the target database identity, run the pinned CLI on this
project's network. Password is passed through the environment, not a URL argument:

~~~powershell
$settings = ConvertFrom-StringData (Get-Content infra/app/local/postgres.env -Raw)
$previousPassword = $env:PGPASSWORD
try {
    $env:PGPASSWORD = $settings.POSTGRES_PASSWORD
    $migrationPath = (Resolve-Path apps/db/migrations).Path
    docker run --rm --network ce1-paula-app_default --env PGPASSWORD --mount "type=bind,source=$migrationPath,target=/migrations,readonly" migrate/migrate:v4.19.1 -path=/migrations -database 'postgres://ce1_paula_app@postgres:5432/ce1_paula_app?sslmode=disable' up
    if ($LASTEXITCODE -ne 0) { throw 'Migration failed: stop; do not force/reset.' }
    docker run --rm --network ce1-paula-app_default --env PGPASSWORD --mount "type=bind,source=$migrationPath,target=/migrations,readonly" migrate/migrate:v4.19.1 -path=/migrations -database 'postgres://ce1_paula_app@postgres:5432/ce1_paula_app?sslmode=disable' version
    if ($LASTEXITCODE -ne 0) { throw 'Migration status check failed.' }
} finally {
    $env:PGPASSWORD = $previousPassword
    $settings.Clear()
}
~~~

The migration container is a temporary CLI, not another service. It mounts only
the migration SQL read-only and cannot reach the Keycloak database network.
Docker administrators can inspect container environment variables; this is local
development secret handling, not a production secret-management mechanism.

Read-only inspection does not require printing credentials:

~~~powershell
docker exec ce1-paula-app-postgres psql -X -U ce1_paula_app -d ce1_paula_app -c "SELECT current_database(), current_user, version, dirty FROM public.schema_migrations;"
docker exec ce1-paula-app-postgres psql -X -U ce1_paula_app -d ce1_paula_app -c "SELECT schemaname, tablename FROM pg_tables WHERE schemaname IN ('public','auth') ORDER BY 1,2;"
~~~

Expected migration status after P2: version 6, dirty=false. If any migration
fails, stop and investigate; do not drop schemas or use force as recovery.

## Go connection configuration

Paula's startup reads DATABASE_URL (or -pgsock). Prefer the environment so the
password is absent from process arguments. In the shell that will later start
the application, populate it privately:

~~~powershell
$settings = ConvertFrom-StringData (Get-Content infra/app/local/postgres.env -Raw)
$env:DATABASE_URL = 'postgres://ce1_paula_app:' + [Uri]::EscapeDataString($settings.POSTGRES_PASSWORD) + '@127.0.0.1:55433/ce1_paula_app?sslmode=disable'
$settings.Clear()
~~~

Do not echo DATABASE_URL. This only sets configuration; it does not start the application. The P3 composition reuses the existing GORM pool via db.DB() for AuthStore. Follow apps/README.md for the required private TLS/OIDC settings and HTTPS startup.

The local owner is the PostgreSQL image's development bootstrap role with broad
privileges. Migration ownership must be separated from least-privilege runtime
access before deployment. No extra extension is needed on PostgreSQL 17;
gen_random_uuid() is built in. Local sslmode=disable is an isolated development
exception: certificate-verified PostgreSQL TLS remains a deployment requirement.

## Stop and restart without deleting data

~~~powershell
docker compose --env-file infra/app/local/postgres.env -p ce1-paula-app -f infra/app/compose.yaml stop postgres
docker compose --env-file infra/app/local/postgres.env -p ce1-paula-app -f infra/app/compose.yaml start --wait --wait-timeout 120 postgres
~~~

After a host restart, start Docker Desktop first, then use the start command and
check ps and migration status. Do not use down -v, volume prune or delete/reset
the volume. No cleanup of retained Keycloak/test infrastructure is required.

## P2 verification

Migrations 1-6 applied successfully to a verified fresh database. Read-only checks
confirmed the four application tables, three auth tables, 15 auth columns, seven
auth indexes, 16 auth constraints and clean migration version 6. The only installed
extension is the default plpgsql. An ignored local Go probe verified host
password-authenticated GORM access and its underlying sql.DB in a read-only
transaction. It neither starts the application nor uses the authdev harness.

No fabricated incidents, authentication fixtures or destructive tests were used.
No container/volume belonging to Keycloak or the auth test fixture was changed.
Application authentication/authorization wiring and any schema rollback exercise
are outside P2.

References: [golang-migrate PostgreSQL driver](https://github.com/golang-migrate/migrate/tree/v4.19.1/database/postgres),
[PostgreSQL 17 UUID function](https://www.postgresql.org/docs/17/functions-uuid.html).
