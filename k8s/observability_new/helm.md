# Helm

Από το root του repo.

```sh
helm repo add grafana https://grafana.github.io/helm-charts
helm repo add prometheus-community https://prometheus-community.github.io/helm-charts
helm repo update
```

```sh
helm install loki grafana/loki -n default -f k8s/observability_new/loki_k3s.yaml
```

```sh
helm install alloy grafana/alloy -n default -f k8s/observability_new/alloy_k3s.yaml
```

```sh
helm install monitoring prometheus-community/kube-prometheus-stack -n default -f k8s/observability_new/promitheus_values.yaml
```

```sh
helm install tempo grafana/tempo -n default -f k8s/observability_new/tempo_k3s.yaml
```
