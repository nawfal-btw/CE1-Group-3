// Package support contains adapters shared by the application boundaries.
package support

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"strconv"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
)

// HTTPMetrics records request latency and failed request origins.
type HTTPMetrics struct {
	failures *prometheus.CounterVec
	duration *prometheus.HistogramVec
}

func newHTTPMetrics() (*HTTPMetrics, *prometheus.Registry) {
	failures := prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "ce1_http_request_failures_total",
		Help: "Completed non-successful HTTP requests.",
	}, []string{"route", "status"})
	duration := prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Name: "ce1_http_request_duration_seconds",
		Help: "HTTP request duration.",
	}, []string{"route"})
	registry := prometheus.NewRegistry()
	registry.MustRegister(failures, duration)
	return &HTTPMetrics{failures: failures, duration: duration}, registry
}

func (m *HTTPMetrics) Complete(_ context.Context, route string, status int, duration time.Duration) {
	if m == nil {
		return
	}
	if status < http.StatusOK || status >= http.StatusMultipleChoices {
		m.failures.WithLabelValues(route, strconv.Itoa(status)).Inc()
	}
	m.duration.WithLabelValues(route).Observe(duration.Seconds())
}

// Observability owns the optional tracing provider and private metrics server.
type Observability struct {
	metrics        *HTTPMetrics
	tracerProvider *sdktrace.TracerProvider
	metricsServer  *http.Server
}

func (o *Observability) Metrics() *HTTPMetrics {
	if o == nil {
		return nil
	}
	return o.metrics
}

// InitObservability enables bounded OTLP trace export and a loopback-only Prometheus endpoint
// when OBSERVABILITY_ENABLED is true. It otherwise leaves OpenTelemetry at its default no-op
// provider and returns nil.
func InitObservability(ctx context.Context, logger *slog.Logger) (*Observability, error) {
	if os.Getenv("OBSERVABILITY_ENABLED") != "true" {
		return nil, nil
	}

	exporter, err := otlptracehttp.New(ctx,
		otlptracehttp.WithTimeout(2*time.Second),
		otlptracehttp.WithRetry(otlptracehttp.RetryConfig{Enabled: false}),
	)
	if err != nil {
		return nil, fmt.Errorf("create OTLP trace exporter: %w", err)
	}
	ratio := 0.1
	if raw := os.Getenv("OTEL_TRACES_SAMPLER_ARG"); raw != "" {
		if parsed, err := strconv.ParseFloat(raw, 64); err == nil && parsed >= 0 && parsed <= 1 {
			ratio = parsed
		}
	}
	provider := sdktrace.NewTracerProvider(
		sdktrace.WithResource(resource.NewSchemaless(attribute.String("service.name", "ce1-api"))),
		sdktrace.WithSampler(sdktrace.ParentBased(sdktrace.TraceIDRatioBased(ratio))),
		sdktrace.WithBatcher(exporter,
			sdktrace.WithMaxQueueSize(1024),
			sdktrace.WithMaxExportBatchSize(128),
			sdktrace.WithBatchTimeout(time.Second),
		),
	)
	otel.SetTracerProvider(provider)
	otel.SetTextMapPropagator(propagation.TraceContext{})

	metrics, registry := newHTTPMetrics()
	address := os.Getenv("OBSERVABILITY_METRICS_ADDR")
	if address == "" {
		address = "127.0.0.1:9091"
	}
	listener, err := net.Listen("tcp", address)
	if err != nil {
		logger.Warn("metrics listener unavailable", "error", err)
		return &Observability{metrics: metrics, tracerProvider: provider}, nil
	}
	mux := http.NewServeMux()
	mux.Handle("GET /metrics", promhttp.HandlerFor(registry, promhttp.HandlerOpts{}))
	server := &http.Server{
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}
	go func() {
		if err := server.Serve(listener); err != nil && err != http.ErrServerClosed {
			logger.Warn("metrics listener stopped", "error", err)
		}
	}()
	return &Observability{metrics: metrics, tracerProvider: provider, metricsServer: server}, nil
}

// Shutdown flushes pending trace spans and stops the private metrics listener.
func (o *Observability) Shutdown(ctx context.Context) error {
	if o == nil {
		return nil
	}
	if o.metricsServer != nil {
		if err := o.metricsServer.Shutdown(ctx); err != nil {
			return fmt.Errorf("stop metrics server: %w", err)
		}
	}
	if o.tracerProvider != nil {
		if err := o.tracerProvider.Shutdown(ctx); err != nil {
			return fmt.Errorf("flush trace provider: %w", err)
		}
	}
	return nil
}
