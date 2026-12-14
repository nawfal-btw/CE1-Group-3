# Optional development observability

This adds telemetry to the existing teammate Compose environment. Ordinary startup
does not enable these services. Kubernetes manifests, application authorization,
database schemas and Tailscale registrations are unchanged.

## Start

Complete the normal setup in [apps/README.md](../../apps/README.md) first. From `apps`,
copy `../infra/observability/.env.example` to `../infra/observability/.env`, which the
shared Git rules ignore. Set an independently generated Grafana password
(for example, `openssl rand -hex 32`), an unused loopback port and the trace sampling
ratio. Protect that file as you do the ordinary application `.env`.

```sh
docker compose --env-file .env --env-file ../infra/observability/.env -f compose.yaml -f compose.tailscale.yaml -f ../infra/observability/compose.yaml up -d --build
```

Keep the existing project name and application secrets. The first optional startup
recreates the application ingress container to attach its private telemetry network;
its named Tailscale state and the databases persist. A brief application interruption
is expected. It does not initialize databases or register replacement nodes.

Open `http://127.0.0.1:23000` (or your configured port), sign in as `admin` with your
private Grafana password, and open **CE1 application**. Prometheus, Loki and Tempo
data sources are provisioned automatically. In Explore, select Loki and query
`{service_name="ce1-api"}`; expand a JSON log's TraceID link to its Tempo trace.
Use the project label if multiple development stacks share a Docker host.

Use the same explicit file arguments for subsequent optional-stack commands.
To stop collection without stopping the application:

```sh
docker compose --env-file .env --env-file ../infra/observability/.env -f compose.yaml -f compose.tailscale.yaml -f ../infra/observability/compose.yaml stop grafana alloy socket-proxy prometheus loki tempo
```

The API continues normally when telemetry storage is stopped. To disable its SDK and
private metrics listener as well, return to ordinary `docker compose up -d --build`.
Compose may warn about retained optional containers; do not remove volumes. Restart
the optional stack with the full command when needed.

## Instrumentation

- Structured JSON stdout logs contain method, registered route pattern, status,
  duration, request ID and trace ID. Unknown routes use `unmatched`. Raw URLs,
  queries, identity/business objects and raw error messages are omitted.
- A separate metrics listener is enabled only with `OBSERVABILITY_ENABLED=true`.
  Its default is `127.0.0.1:9091`; the optional overlay binds `:9091` inside the
  private ingress namespace for Prometheus. No metrics or ingestion port is
  published or added to Tailscale Serve. HTTP, Go/process and existing shared
  PostgreSQL pool metrics are included; no user or resource identifiers are labels.
- Existing application spans are retained. The HTTP boundary, native pgx query
  hooks and Keycloak/LocalAPI HTTP transports add spans without SQL, arguments,
  headers or bodies. The JWKS library's own background refresh is not separately
  instrumented. No browser tokens are exposed to JavaScript.
- Traces export directly to Tempo over the private network. Sampling defaults to
  10%; use `TRACE_SAMPLE_RATIO=1` for focused verification. A bounded asynchronous
  queue and two-second export timeout keep outages out of the request path.
- Prometheus retains at most 48 hours/256 MB of samples. Loki and Tempo retain
  24 hours. Retention deletion is asynchronous and is not a hard filesystem quota.
  API and observability-container stdout files rotate at 10 MB, three files each.
  Named volumes persist across ordinary stop/start; monitor host disk space.

## Docker log access security

Only `socket-proxy` mounts the Docker socket. It has no published port and shares
its private collection network only with Alloy. Its GET allowlist is limited to
API version/ping, container and network discovery, container inspection and logs.
All mutation methods, exec, images, volumes, events and other endpoints are denied.
Alloy falls back from the denied HEAD ping to the allowed GET ping.

Inspection is required by Alloy's Docker reader to determine TTY/log framing.
It can reveal environment credentials. Discovery filters select only this Compose
project's API, and only fixed service/project labels are forwarded to Loki;
inspection contents, environment variables and Docker labels are not forwarded.
The static proxy allowlist accepts full container IDs: **a compromised Alloy can
inspect/read logs from other containers**, despite the collection filter. Narrowing
this dynamically to one changing API ID would require extra authorization/setup
machinery and is intentionally outside this minimal development setup.

The proxy itself has Docker-host authority through its socket even though the
mount is read-only and HTTP mutations are denied. A read-only socket mount does
not restrict Docker API operations. Treat both proxy and collector as trusted;
use this optional stack only on a trusted development host. Grafana is loopback-only
and still requires its password; do not publish it through the application ingress.
Kubernetes will use native container log collection, not this Docker socket design.

## Focused checks

Run the existing Go tests and vet from `apps`. Make an authenticated application
request and inspect request counters, latency, runtime and pool panels. A controlled
unavailable LocalAPI socket in an **isolated test API** produces a correlated 503
log/trace without breaking ordinary profile reads. Never disrupt the working vehicle
environment just to generate a telemetry failure. Stopping optional stores must leave
ordinary API requests functional. No authentication or database initialization test
is necessary on an existing persistent environment.

The stack is single-instance development tooling: no alerting, telemetry HA, frontend
tracing, audit ledger or Kubernetes observability deployment is included.
