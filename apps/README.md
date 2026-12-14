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

## Tailscale vehicle authentication PoC

Native login, bearer validation, refresh/logout, Wails and existing manning rules
are retained. Vehicle requests additionally require a verified Tailscale node that
matches the resource's nullable unique `tailscale_node_id` association.

Apply migration `000004_bind_resource_terminal` after this branch's migrations1-3;
never apply this history to a salekin database. Existing deployments were not migrated.

Configure the API using the approved private ingress/LocalAPI topology:

```text
TAILSCALE_LOCALAPI_SOCKET=/localapi/tailscaled.sock
TAILSCALE_TRUSTED_PROXIES=<observed immediate proxy CIDR(s)>
TAILSCALE_INGRESS_HOST=<exact application HTTPS hostname>
```

Compose passes these optional values from its environment/.env. Also supply the
lookup socket mount and private HTTPS ingress; this patch starts no extra services.
Point the native API URL at that HTTPS origin. Restrict backend access to the trusted
proxy using private networking/NetworkPolicy; CIDRs alone are insufficient. Socket
access must permit WhoIs without daemon management. No loopback or caller identity
header is automatically trusted. The backend LocalAPI integration runs on Linux.

Missing/invalid configuration or failed lookup disables vehicle operations with503
while ordinary native authentication/reads remain available. Wrong terminal or forged
forwarding is denied. No passwords, tokens or LocalAPI response bodies are exposed.

An own-agency administrator sets the stable node ID in Resources. PATCH omission
preserves it; null clears it. An explicit association update clears manning so the
replacement terminal is usable. Blank or duplicate associations use the existing400 response.
The native Resource terminal screen discovers its vehicle through GET
`/api/v1/ops/resources/terminal`, then uses explicit Man terminal/End session actions.
PUT/DELETE manning and responder assignment transitions verify the originating node.
Original rules remain: accept/reject use manning, complete/cancel use the accepting
responder. Dispatcher cancellation needs no device lookup. Minimal resource locks
keep the mapping stable during writes; no new employee lifecycle or session policy.

Native logout/expiry retain existing behavior and do not automatically unman vehicles.
This PoC adds no browser sessions, session-specific claims, ETA or crew functionality.
Live native-device acceptance requires deploying this branch behind verified ingress.
