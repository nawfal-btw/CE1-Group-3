# Optional local k3d test cluster

This setup is only a Windows/Docker Desktop K3s test environment, not an application
requirement. Standard Linux K3s uses the parent manifests without k3d or Docker
Desktop. Keep kubeconfig, tools, images and credentials outside the repository.

Verified local versions: k3d v5.9.0, K3s v1.36.4-k3s1. Download k3d from its official
GitHub release and verify the release checksums before running it.

```sh
k3d cluster create ce1-native-poc-20261215 --servers 1 --agents 0 --no-lb --api-port 127.0.0.1:26543 --servers-memory 3g --image rancher/k3s:v1.36.4-k3s1 --k3s-arg "--disable=traefik,servicelb,metrics-server@server:0" --kubeconfig-update-default=false --kubeconfig-switch-context=false --wait --timeout 180s
k3d kubeconfig get ce1-native-poc-20261215 > PRIVATE_KUBECONFIG
```

Use a unique cluster name and unused local API port. Set KUBECONFIG to the private
file for subsequent kubectl/Helm commands; do not overwrite the default context.
K3s default network-policy controller is deliberately NOT disabled. A focused
allow/deny ingress and egress check passed on this cluster before app deployment.
Local-path PVC data persists in the node container; preserve the cluster/container.
This storage is local testing storage, not a backup or HA solution.

```sh
docker build --provenance=false -t ce1-native-api:bd8cabd apps
k3d image import ce1-native-api:bd8cabd -c ce1-native-poc-20261215
```

Single-platform image export avoids the observed Docker Desktop multi-platform
attestation import mismatch. Only the API needs importing; other pinned images
can be pulled normally. On standard K3s publish the same application image to a
reachable registry or import it through the node's container runtime instead.
No k3d-specific setting is present in the application manifests.

Before creating this cluster, check Windows/Docker VM memory and disk. Stop if
unsafe; never stop or remove unrelated environments to make room without approval.
The existing kind cluster is separate and preserved. The local control-plane
container is capped at3GiB when telemetry is enabled; this does not establish production sizing.
