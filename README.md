# Emergency Coordination ? native K3s PoC

Go API, native Wails/Svelte client, Keycloak OAuth/PKCE, bearer authentication,
persistent PostgreSQL sessions and Tailscale-verified vehicle manning/operations.
Includes SSE updates, separate application/Keycloak PostgreSQL, canonical demo
seeding and optional Kubernetes-native logging, tracing and metrics.

## Start here

- [Connect a native client or deploy fresh Linux K3s](k8s/README.md).
- [Optional observability and Grafana Explore](k8s/observability/README.md).
- [API contract](apps/api-contract.md) and [application notes](apps/README.md).
- [Local k3d testing only](k8s/local/README.md); k3d/Docker Desktop is not required on Linux K3s.

Use your own tailnet, registry, private credentials and stable device node ID.
All deployment-specific values in example configuration must be replaced.
Rasmus's existing Compose configuration is retained; no additional Compose target
is introduced. apps/SETUP.md is preserved byte-for-byte as a **legacy Salekin
browser/Compose guide**; use k8s/README.md for this branch's native application.

## Scope and limitations

This is a working **single-replica PoC**. Multi-replica deployment, distributed SSE
delivery, automatic lookup registration, automatic trusted-proxy updates and
failover verification are deferred. Lookup Pod replacement requires registration;
proxy IP changes require configuration updates. Existing accepted session/replay
and no-automatic-unmanning limitations are documented in apps/README.md.
