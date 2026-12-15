# Native application on K3s

One API replica, Operator HTTPS ingress, independent lookup sidecar, application
PostgreSQL and separate Keycloak PostgreSQL. These manifests use ordinary Kubernetes
resources and work on Linux K3s; local k3d instructions are separate in `local/README.md`.
No browser/BFF authentication or telemetry services are deployed.

## Inputs

Use an explicit kubeconfig. Require a NetworkPolicy-enforcing CNI (K3s default
kube-router controller must remain enabled), a default persistent StorageClass,
and the existing Tailscale OAuth client/tags. Protect `ce1-native-system` and its
Pod labels/RBAC: untrusted users must not create or alter ingress proxy Pods.
Use fresh namespaces/databases; never point these jobs at a previous environment.

Build `apps/Dockerfile`, publish/load the image, and set its reference in
`api-deployment.yaml`. Adjust the two hostnames in `ingress.yaml.example`, lookup
hostname in `api-deployment.yaml`, and tailnet suffix in a private copy of
`config.env.example`. Keep all three existing Tailscale tags; confirm access for
clients to proxy HTTPS and lookup visibility of the intended vehicle peers.
Do not change tailnet policy silently. Register the lookup interactively.

Create namespaces with `kubectl apply -f k8s/namespace.yaml`. Privately prepare:

| Secret | Keys / contents |
|---|---|
| app-database | POSTGRES_USER, POSTGRES_DB, POSTGRES_PASSWORD, DATABASE_URL |
| keycloak-database | POSTGRES_USER, POSTGRES_DB, POSTGRES_PASSWORD |
| keycloak-client | KEYCLOAK_ADMIN_CLIENT_SECRET |
| keycloak-bootstrap | KC_BOOTSTRAP_ADMIN_USERNAME, KC_BOOTSTRAP_ADMIN_PASSWORD |
| keycloak-realm | emergency-realm.json |
| ce1-native-poc-operator-oauth (operator namespace) | client_id, client_secret |

Generate independent random passwords privately, for example `openssl rand -hex 24`.
Create Secrets using `kubectl -n ce1-native-poc create secret generic NAME
--from-env-file=PRIVATE_FILE`; never commit those files. For the realm use
`--from-file=emergency-realm.json=PRIVATE_REALM_FILE`. Base that realm on
`apps/keycloak/config/emergency-realm.json`, replace the admin-client secret,
and provision native username/password accounts with the exact IDs in `seed.sql`.
Retain emergency-desktop public-client PKCE/loopback callbacks and API audience.
No passkeys are required. The initial local demonstration credentials are private.

## Deploy in order

Install pinned tailscale-operator chart 1.106.4 into `ce1-native-system` with
`operator-values.yaml` and the existing scoped OAuth Secret. Use the same image
versions on Linux. Create `ce1-auth-config` from the private configuration with
`kubectl -n ce1-native-poc create configmap ce1-auth-config --from-env-file=PRIVATE_CONFIG`.
Initially trust no real proxy address (e.g. documentation-only `192.0.2.1/32`).

```sh
kubectl -n ce1-native-poc apply -f k8s/proxy-class.yaml -f k8s/network-policy.yaml
kubectl -n ce1-native-poc apply -f k8s/postgres-pvc.yaml -f k8s/postgres-service.yaml -f k8s/postgres.yaml -f k8s/keycloak.yaml
kubectl -n ce1-native-poc wait --for=condition=Ready pod/app-postgres-0 pod/keycloak-postgres-0 --timeout=180s
kubectl -n ce1-native-poc create configmap app-migrations --from-file=apps/db/migrations
kubectl -n ce1-native-poc apply -f k8s/migrate.yaml
kubectl -n ce1-native-poc wait --for=condition=complete job/app-migrate --timeout=180s
```

Verify `current_database()`/`current_user` identify the NEW application database
before migration, then verify `SELECT version,dirty FROM schema_migrations` returns
`5,false`. Run `seed.sql` exactly once against that database via `psql -v
ON_ERROR_STOP=1`, preferably inside an explicit transaction. Do not run
`apps/db/seed.sql`: it is an older complete schema/bootstrap, not this seed.
Do not run migrations at ordinary startup. If a Job fails, inspect it; do not
blindly retry an uncertain database operation or overwrite migration history.

```sh
kubectl -n ce1-native-poc apply -f k8s/api-service.yaml -f k8s/ingress.yaml.example
kubectl -n ce1-native-system get pods -l tailscale.com/parent-resource=api -o wide --show-labels
```

Verify the API proxy's actual parent-type=ingress, parent-resource=api and
parent-resource-ns=ce1-native-poc labels, namespace and backend source IP.
Set TAILSCALE_TRUSTED_PROXIES to that observed IP/32 in ce1-auth-config, then
apply `api-deployment.yaml`. The exact namespace/Pod selectors in NetworkPolicy
are essential; a trusted CIDR by itself is insufficient. Verify direct backend
access from an unrelated Pod fails. If the proxy Pod/IP changes, update the
observed address and restart the API before vehicle operations can work again.

Open the lookup registration link privately from the lookup container logs;
authorize its configured hostname with tag:ce1-r7b6-lookup. Verify WhoIs sees the
originating laptop's stable node ID, not the ingress node. State is intentionally
per-Pod emptyDir: API Pod replacement requires manual lookup registration.
The API mounts only the socket, not daemon state. A read-only socket mount does
not itself authorize LocalAPI calls; verify WhoIs as API UID65532 and denial of
management writes. API service-account token mounting is disabled.

## Native client and verification

Set EMERGENCY_API_URL to `https://API_HOST/api/v1`,
EMERGENCY_OIDC_ISSUER_URL to `https://IDP_HOST/realms/emergency`, and
EMERGENCY_OIDC_CLIENT_ID to `emergency-desktop`, then launch the existing native
application. Its upstream keyring name is shared between installations: do not
run different environments against the same saved credential entry. The local
verification executable uses a private build-only keyring name.

Verify native login, site-admin terminal association, responder discovery/manning,
dispatcher request, responder accept/complete and completed history. Check SSE
updates and controlled inactivity unlock/logout with database timestamps rather
than waiting. Observe preservation of the original session deadline at unlock.
Unmanning on logout remains outside this PoC. No multi-replica delivery is claimed:
SSE uses a process-local broker. Add Kubernetes-native telemetry separately after
core acceptance; never import the Compose Docker socket log collector.

Keep PVCs, Secrets, Tailscale state and old environments. Do not use blanket cleanup
or reinstall databases to resolve application errors. New native Keycloak identities
are isolated from old providers; changing credentials here does not change them.

For simultaneous dispatcher/responder demos, use separate browser cookie profiles.
The dispatcher private demo build opens Chrome Incognito; production OAuth is unchanged.
