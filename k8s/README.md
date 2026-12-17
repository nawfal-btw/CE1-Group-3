# Native EMS on K3s

Run repository commands from its root unless stated otherwise. Both workflows use
your own Tailscale devices and private credentials; no existing database is required.

## 1. Connect a native client to an existing deployment

### Access and build

Obtain the **API HTTPS hostname**, **Keycloak HTTPS issuer**, private account
credentials and tailnet/tester-group approval from the deployment owner. Install
Tailscale, join that tailnet and keep it connected. No database, Kubernetes or Docker
is needed on a client.

Use a supplied native executable, or clone this branch and build on the target OS.
Install the Go version required by `apps/desktop/go.mod`, Node.js LTS/npm and the
[Wails v2 platform prerequisites](https://v2.wails.io/docs/gettingstarted/installation/)
(**not Wails v3**). Windows needs WebView2; macOS needs Xcode Command Line Tools;
Linux needs a graphical desktop with an unlocked Secret Service keyring.

```sh
go install github.com/wailsapp/wails/v2/cmd/wails@v2.10.2
cd apps/desktop
export PATH="$(go env GOPATH)/bin:$PATH" # Linux/macOS
wails doctor
wails build
```

On modern Debian/Ubuntu, install `build-essential pkg-config libgtk-3-dev
libwebkit2gtk-4.1-dev` with the package manager and use `wails build -tags webkit2_41`
instead. macOS can install its tools with `xcode-select --install` if missing.
Wails builds the frontend and native executable; no private demo overlay is needed.

Set these values in the **same terminal used to launch** (replace hostnames):

```sh
export EMERGENCY_API_URL="https://API_HOST/api/v1"
export EMERGENCY_OIDC_ISSUER_URL="https://IDP_HOST/realms/emergency"
export EMERGENCY_OIDC_CLIENT_ID="emergency-desktop"
# Linux, from apps/desktop:
./build/bin/emergency-coordination
# macOS: run the generated bundle's executable so it inherits these variables:
# "$(find build/bin -type f -path '*/Contents/MacOS/*' -print -quit)"
```

Windows: put the installed Go bin directory on PATH with
`$env:Path += ";$(go env GOPATH)\bin"` before running `wails doctor`/`wails build`.
Then, from `apps/desktop`:

```powershell
$env:EMERGENCY_API_URL='https://API_HOST/api/v1'
$env:EMERGENCY_OIDC_ISSUER_URL='https://IDP_HOST/realms/emergency'
$env:EMERGENCY_OIDC_CLIENT_ID='emergency-desktop'
.\build\bin\emergency-coordination.exe
```

Do **not** set EMERGENCY_TERMINAL_RESOURCE_ID: discovery uses verified Tailscale
identity. Sign in securely through the existing Keycloak username/password flow.
Passwords come privately from the deployment owner, not from this repository.
Fresh canonical installations provide:

| Username | Role | Agency |
|---|---|---|
| siteadmin | Site administrator | Region Nord EMS |
| responder | Responder | Region Nord EMS |
| dispatcher | Dispatcher | Aalborg Dispatch Centre |
| calltaker | Call taker | Aalborg Dispatch Centre |

Existing deployments may have different agencies/accounts: verify the displayed
agency and select a compatible vehicle. Do not reseed or reset their databases.

### Associate this device and man a vehicle

Retrieve the stable ID **on the tester's own Tailscale-connected device**:

```sh
# Linux/macOS, with the tailscale CLI and jq installed:
tailscale status --json | jq -r '.Self.ID'
```

```powershell
# Windows PowerShell:
(tailscale status --json | ConvertFrom-Json).Self.ID
```

Use the opaque `Self.ID`, not an IP address, hostname or public node key. A tagged
terminal also needs the administrator-approved tag permissions described below.

1. Sign in as `siteadmin`; open **Resources**, select **Rapid Response 2**, paste
   this ID into **Terminal stable node ID (optional)**, and **Save changes**.
   Use an available, operational, unmanned vehicle in your own agency. Changing
   an existing association ends its manning; do not repurpose another tester's vehicle.
2. Sign out, then sign in as the same-agency `responder` **on the associated device**.
   Open **Resource terminal**: it automatically discovers the vehicle. Click **Man
   vehicle**. Do not enter a resource ID or send identity headers manually.
3. As `dispatcher`, open an owned open incident, select Region Nord EMS and the
   now-manned vehicle, and request it. Responder refreshes the queue, accepts,
   completes, and opens completed history. Seeded historical assignments remain intact.

For simultaneous roles use separate machines/OS user sessions, with separate browser
cookies and keyrings. A single native installation can sign out and switch roles
sequentially; logout intentionally leaves vehicle manning in place. Do not share
its fixed OS keyring entry between environments. Thirty-minute idle locking,
fresh-authentication unlock and the original twelve-hour deadline remain unchanged.

## 2. Deploy on a fresh standard Linux K3s cluster

### Cluster and environment-specific inputs

Use a Ready Linux K3s cluster with a default persistent StorageClass, working DNS,
outbound HTTPS/Tailscale connectivity and **enforced NetworkPolicies**. Default
Flannel plus K3s's kube-router controller is supported: do not disable network-policy
support. Follow [K3s installation](https://docs.k3s.io/quick-start) if not installed.
Install kubectl and [Helm](https://helm.sh/docs/intro/install/) on the administrative
machine. Use a private kubeconfig (`export KUBECONFIG=/path/to/your/kubeconfig`):

```sh
kubectl get nodes
kubectl get storageclass
```

Use a fresh cluster/namespaces and new databases. The manifests require only standard
Kubernetes/K3s; Docker Desktop/k3d are not server dependencies. Local k3d creation and
image-import commands are separately documented in [local/README.md](local/README.md).
Choose adequate memory (our core plus telemetry used about2.34GiB; reserve headroom).

Before applying, make only these environment-specific edits in your checkout:

| Input | Where |
|---|---|
| Reachable API image registry/tag | `api-deployment.yaml` |
| Unique API/IDP Tailscale machine names | `ingress.yaml.example` TLS hosts |
| Unique lookup name | `api-deployment.yaml`, TS_HOSTNAME |
| Unique Operator name | `operator-values.yaml`, operatorConfig.hostname |
| Tailnet HTTPS names/issuer | private copy of `config.env.example` |
| Credentials | private env files / Kubernetes Secrets below |
| Default storage choice; optional imagePullSecrets | PVCs / API Pod, if needed |

Keep namespaces/selectors/tag names consistent across manifests. Reuse the supplied
namespace names on a separate cluster; choose unused machine names in Machines AND
Services so existing tailnet deployments are preserved. The example tailnet suffix
is only an example: replace it everywhere with your own. No personal device ID is seeded.

Build/push an image using Docker or Podman on a build machine, then set the same
reference in `api-deployment.yaml` (YAML does not expand shell variables). Configure
an imagePullSecret if the registry is private; the K3s node itself needs no Docker.

```sh
API_IMAGE=YOUR_REGISTRY/YOUR_TEAM/ce1-native-api:YOUR_TAG
docker build -t "$API_IMAGE" apps
docker push "$API_IMAGE"
```

### Tailscale administrator setup

Enable MagicDNS and HTTPS certificates. Preserve existing policy; merge only the
needed entries, replacing the group members with authorized tester identities:

```json
"groups": {"group:ce1-testers": ["TESTER@example.org"]},
"tagOwners": {
  "tag:ce1-r7b6-operator": ["autogroup:admin"],
  "tag:ce1-r7b6-proxy": ["tag:ce1-r7b6-operator", "autogroup:admin"],
  "tag:ce1-r7b6-lookup": ["autogroup:admin"]
},
"grants": [
  {"src":["group:ce1-testers"],"dst":["tag:ce1-r7b6-proxy"],"ip":["tcp:443"]},
  {"src":["tag:ce1-r7b6-lookup"],"dst":["group:ce1-testers"],"ip":["tcp:65535"]}
]
```

This is a **fragment**, not a replacement policy. The second grant gives lookup
real peer visibility/outbound permission; it is not metadata-only and requires no
65535 listener. For tagged vehicle devices, add their approved tag to HTTPS sources
and lookup destinations too; user-group rules do not cover tagged nodes. Policy
changes require the tailnet administrator; client access alone never authorizes
an application operation. No grant to backend4000, database5432 or metrics9091 is needed.

Create/reuse an Operator OAuth client restricted to the Operator tag, with the
pinned Operator's write permissions for Devices/Core, Auth Keys and Services
([Operator setup](https://tailscale.com/kb/1236/kubernetes-operator)). Keep its
client_id/client_secret private. No reusable authentication key is needed for lookup.

### Private configuration and separate databases

Keep your files outside the checkout with owner-only permissions; generate each
independent password/secret with `openssl rand -hex 24`.

```sh
umask 077
export CE1_PRIVATE_DIR="$HOME/.config/ce1-native"
mkdir -p "$CE1_PRIVATE_DIR"
cp k8s/config.env.example "$CE1_PRIVATE_DIR/config.env"
kubectl apply -f k8s/namespace.yaml
```

Edit config.env with the chosen API/IDP HTTPS hostnames. Keep the internal JWKS/admin
URLs and audience/client IDs as supplied. Set TAILSCALE_TRUSTED_PROXIES=192.0.2.1/32
initially (trust no real proxy). Keep OBSERVABILITY_ENABLED=false unless opting in.
Create these private env files, **one key=value per line**:

| File / Secret name | Contents |
|---|---|
| app-database.env / app-database | POSTGRES_USER=ce1_app; POSTGRES_DB=ce1_native; POSTGRES_PASSWORD=NEW_APP_PASSWORD; DATABASE_URL=postgres://ce1_app:NEW_APP_PASSWORD@postgres-service:5432/ce1_native?sslmode=disable |
| keycloak-database.env / keycloak-database | POSTGRES_USER=ce1_keycloak; POSTGRES_DB=ce1_keycloak; POSTGRES_PASSWORD=DIFFERENT_NEW_PASSWORD |
| keycloak-client.env / keycloak-client | KEYCLOAK_ADMIN_CLIENT_SECRET=NEW_RANDOM_SECRET |
| keycloak-bootstrap.env / keycloak-bootstrap | KC_BOOTSTRAP_ADMIN_USERNAME=admin; KC_BOOTSTRAP_ADMIN_PASSWORD=NEW_RANDOM_PASSWORD |
| keycloak-fixtures.env / keycloak-fixtures | DEV_DISPATCHER_PASSWORD, DEV_RESPONDER_PASSWORD, DEV_CALLTAKER_PASSWORD, DEV_SITEADMIN_PASSWORD, each assigned a private password |
| operator.env / ce1-native-poc-operator-oauth | client_id and client_secret from the authorized OAuth client |

Use generated hex passwords directly in DATABASE_URL; otherwise URI-encode them.
The two database services/PVCs and passwords are independent. If changing the
Keycloak database name, also change KC_DB_URL in `keycloak.yaml`.

```sh
kubectl -n ce1-native-poc create secret generic app-database --from-env-file="$CE1_PRIVATE_DIR/app-database.env"
kubectl -n ce1-native-poc create secret generic keycloak-database --from-env-file="$CE1_PRIVATE_DIR/keycloak-database.env"
kubectl -n ce1-native-poc create secret generic keycloak-client --from-env-file="$CE1_PRIVATE_DIR/keycloak-client.env"
kubectl -n ce1-native-poc create secret generic keycloak-bootstrap --from-env-file="$CE1_PRIVATE_DIR/keycloak-bootstrap.env"
kubectl -n ce1-native-poc create secret generic keycloak-fixtures --from-env-file="$CE1_PRIVATE_DIR/keycloak-fixtures.env"
kubectl -n ce1-native-system create secret generic ce1-native-poc-operator-oauth --from-env-file="$CE1_PRIVATE_DIR/operator.env"
kubectl -n ce1-native-poc create secret generic keycloak-realm --from-file=emergency-realm.json=apps/keycloak/config/emergency-realm.json
kubectl -n ce1-native-poc create configmap ce1-auth-config --from-env-file="$CE1_PRIVATE_DIR/config.env"
helm repo add tailscale https://pkgs.tailscale.com/helmcharts
helm repo update tailscale
helm upgrade --install ce1-native-poc-operator tailscale/tailscale-operator --version 1.106.4 --namespace ce1-native-system -f k8s/operator-values.yaml --wait
```

Protect ce1-native-system and its labels/RBAC from untrusted Pod creators. Keycloak
imports the native realm and four fixed UUIDs matching the canonical seed, resolving
password/client-secret placeholders from Secrets. The emergency-desktop public
client retains PKCE and loopback callbacks; no browser/BFF authentication is imported.

### Initialize, expose and register lookup

Run each block only after the previous succeeds. Do not apply directories wholesale,
reset old PVCs or retry uncertain SQL operations.

```sh
kubectl -n ce1-native-poc apply -f k8s/proxy-class.yaml -f k8s/network-policy.yaml
kubectl -n ce1-native-poc apply -f k8s/postgres-pvc.yaml -f k8s/postgres-service.yaml -f k8s/postgres.yaml -f k8s/keycloak.yaml
kubectl -n ce1-native-poc wait --for=condition=Ready pod/app-postgres-0 pod/keycloak-postgres-0 --timeout=180s
kubectl -n ce1-native-poc exec app-postgres-0 -- psql -U ce1_app -d ce1_native -c 'SELECT current_database(),current_user;'
kubectl -n ce1-native-poc create configmap app-migrations --from-file=apps/db/migrations
kubectl -n ce1-native-poc apply -f k8s/migrate.yaml
kubectl -n ce1-native-poc wait --for=condition=complete job/app-migrate --timeout=180s
kubectl -n ce1-native-poc exec app-postgres-0 -- psql -U ce1_app -d ce1_native -c 'SELECT version,dirty FROM schema_migrations;'
```

Confirm the **new** database identity before migration and **5,false** afterward.
Then load the one canonical dataset and wait for Keycloak before starting the API:

```sh
kubectl -n ce1-native-poc create configmap app-seed --from-file=seed.sql=apps/db/seed.sql
kubectl -n ce1-native-poc apply -f k8s/seed.yaml
kubectl -n ce1-native-poc wait --for=condition=complete job/app-seed --timeout=180s
kubectl -n ce1-native-poc rollout status deployment/keycloak --timeout=300s
kubectl -n ce1-native-poc apply -f k8s/api-service.yaml -f k8s/ingress.yaml.example -f k8s/api-deployment.yaml
kubectl -n ce1-native-poc rollout status deployment/api --timeout=180s
kubectl -n ce1-native-poc get ingress
kubectl -n ce1-native-system get pods -l tailscale.com/parent-resource-type=ingress,tailscale.com/parent-resource=api,tailscale.com/parent-resource-ns=ce1-native-poc -o wide --show-labels
```

The canonical seed supplies 5 agencies, 10 users, 5 types, 4 priorities, 8 resources,
3 locations, 8 incidents and all 6 assignment statuses. Conflicts preserve existing
records; no sessions/device IDs are seeded. Ordinary startup does not initialize.
Use this migration/realm history only for fresh installations, not Salekin databases.

From an authorized Tailscale client, request https://API_HOST/api/v1/me (expect401).
Immediately inspect backend connections with
`kubectl -n ce1-native-poc exec deployment/api -c lookup -- netstat -tn`.
The API4000 connection's foreign address must match the generated API proxy Pod IP
(IPv4-mapped addresses are normal). Confirm the exact labels/namespace above and
NetworkPolicy enforcement; do not substitute a gateway or broad cluster CIDR.
Then configure that observed IP and restart **before** registering lookup:

```sh
PROXY_IP=$(kubectl -n ce1-native-system get pods -l tailscale.com/parent-resource-type=ingress,tailscale.com/parent-resource=api,tailscale.com/parent-resource-ns=ce1-native-poc -o jsonpath='{.items[0].status.podIP}')
kubectl -n ce1-native-poc patch configmap ce1-auth-config --type=merge -p "{\"data\":{\"TAILSCALE_TRUSTED_PROXIES\":\"$PROXY_IP/32\"}}"
kubectl -n ce1-native-poc rollout restart deployment/api
kubectl -n ce1-native-poc rollout status deployment/api --timeout=180s
kubectl -n ce1-native-poc logs deployment/api -c lookup
```

Open the lookup authorization link privately, approve the configured lookup hostname,
and confirm tag:ce1-r7b6-lookup in Machines. Confirm the two ingress nodes carry
proxy tags and the Operator its own tag. Check
`kubectl -n ce1-native-poc exec deployment/api -c lookup -- tailscale status`.
Verify HTTPS issuer discovery at https://IDP_HOST/realms/emergency/.well-known/openid-configuration,
then perform workflow1. Successful terminal discovery verifies the originating
peer's WhoIs through the LocalAPI socket as the API runtime user, not the ingress node.
The API mounts only the socket; read-only mounting alone is not authorization.
Unrelated Pods must not reach backend4000. Stop on failed identity/source checks.
A changed proxy IP needs a config update; API Pod replacement requires lookup
registration again because its state uses emptyDir.

### Optional observability

Follow [observability/README.md](observability/README.md) for private Grafana credentials,
ConfigMap creation and `kubectl apply -f k8s/observability/stack.yaml`. It deploys
single-instance Alloy/Loki/Prometheus/Tempo/Grafana with native Kubernetes log access,
not Docker socket access. Set the documented API telemetry variables and restart
only the API, accounting for lookup registration again. Prefer enabling it before
the final lookup registration. Grafana access is localhost port-forward only:

```sh
kubectl -n ce1-observability port-forward --address 127.0.0.1 service/grafana 24300:3000
```

Metrics/ingestion remain internal and are not exposed through app ingress. Keep
PVCs/Secrets/registrations. One API replica only: SSE is process-local; no HA or
multi-replica delivery is claimed. No environment creation or cleanup script is needed.
