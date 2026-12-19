# Minimal optional K3s observability

Reuses existing slog, Prometheus histogram/failure counter and bounded OTLP/HTTP
exporter. Only incident listing adds missing HTTP/application child spans; its
repository span already existed. No new dependencies, Collector or Docker socket.
Alloy tails only API-container logs through the Kubernetes API with a namespaced
Pod/log Role; it has no Secret permissions, host mounts or privileged containers.

## Start

Require memory headroom. The local k3d node cap was increased to3GiB; Grafana needs
512MiB for its bundled plugin startup, other services are limited to128-192MiB.
Use the same manifests on Linux K3s; no Docker Desktop dependency is introduced.

```sh
kubectl create namespace ce1-observability
kubectl -n ce1-observability create secret generic grafana-admin --from-env-file=PRIVATE_GRAFANA_ENV
kubectl -n ce1-observability create configmap telemetry-config --from-file=k8s/observability/prometheus.yaml --from-file=k8s/observability/loki.yaml --from-file=k8s/observability/tempo.yaml --from-file=k8s/observability/datasources.yaml --from-file=k8s/observability/config.alloy
kubectl apply -f k8s/observability/stack.yaml
```

The private Grafana env file contains GF_SECURITY_ADMIN_USER and a randomly
generated GF_SECURITY_ADMIN_PASSWORD. No credentials are published. To enable the
To enable the existing API instrumentation, patch ce1-auth-config with these string values. The API sends OTLP traces and metrics to Alloy; Alloy forwards traces to Tempo and metrics to Prometheus.

```json
{
  "data": {
    "OBSERVABILITY_ENABLED": "true",
    "OTEL_EXPORTER_OTLP_ENDPOINT": "http://alloy.ce1-observability.svc:4318",
    "OTEL_TRACES_SAMPLER_ARG": "1"
  }
}
```

Use `kubectl -n ce1-native-poc patch configmap ce1-auth-config --type=merge
--patch-file=PRIVATE_PATCH_FILE`, then update/restart only the API. The API no
longer needs `OBSERVABILITY_METRICS_ADDR` or the `api-metrics` Service because
metrics are exported through Alloy. Account for lookup emptyDir state: register
it manually after replacement, or privately preserve/restore only that daemon's
own state while the old Pod is stopped.
Never clone a lookup identity into simultaneously running Pods. The verified
rollout preserved its existing identity; no node/policy changes were needed.

```sh
kubectl -n ce1-observability port-forward --address 127.0.0.1 service/grafana 24300:3000
```

Open http://127.0.0.1:24300; Explore provides provisioned Prometheus, Loki and Tempo.
Only this localhost port is forwarded. All services are ClusterIP; NetworkPolicies
restrict ingestion and the separate API9091 listener. App ingress remains on4000.
No runtime metrics route or telemetry ingestion endpoint is added to app ingress.

## Explore queries

Prometheus average seconds per normalized endpoint:

```promql
sum by (route) (rate(ce1_http_request_duration_seconds_sum[5m])) / sum by (route) (rate(ce1_http_request_duration_seconds_count[5m]))
```

P95 seconds per endpoint:

```promql
histogram_quantile(0.95, sum by (route, le) (rate(ce1_http_request_duration_seconds_bucket[5m])))
```

Observed request counts and failures:

```promql
ce1_http_request_duration_seconds_count
ce1_http_request_failures_total
```

Loki uses bounded service_name/namespace/pod labels; route/status/duration/trace_id
remain JSON fields, not index labels. No request bodies, headers, cookies, SQL
parameters or credentials are added to logs/spans. Example:

```logql
{service_name="ce1-api",namespace="ce1-native-poc"} | json | route="GET /api/v1/ops/incidents"
{service_name="ce1-api"} | json | status >= 400
{service_name="ce1-api"} | json | duration_ms > 10
```

Expand a log's trace_id or use its TraceID link, then open it in Tempo. Service
name is ce1-api. Representative hierarchy is request root ->
http.list_incidents -> application.list_incidents -> repository.list_incidents.
All share propagated context. Root status is recorded; 5xx sets span error status.

Single-instance storage: 256Mi PVCs, Loki/Tempo24h retention, Prometheus24h/128MB.
Local-path volume requests are not hard filesystem quotas; this is a bounded,
low-traffic PoC, not durable production monitoring. OTLP export is asynchronous,
queue1024/batch128, timeout2s, retries disabled. Keep underlying PVCs/credentials.
No alerting, dashboards, HA, extra exporters or frontend instrumentation is deployed.

The inherited root-span naming currently repeats the method (`GET GET /...`);
this cosmetic label does not affect parent/child IDs, metrics or correlation.

For a one-off test with no later traffic, use cumulative `_sum / _count` and
`histogram_quantile` over cumulative buckets; rate-based windows may be empty/NaN.
