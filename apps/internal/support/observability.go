// Package support contains adapters shared by the application boundaries.
package support

import (
	"context"
	"log/slog"
	"net"
	"net/http"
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

type Observability struct {
	metrics *HTTPMetrics
}

type HTTPMetrics struct {
	failures *prometheus.CounterVec
	duration *prometheus.HistogramVec
}

func newHTTPMetrics() (*HTTPMetrics, *prometheus.Registry) {
	failures := prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Name: "ce1_http_request_failures_total",
			Help: "Completed non-successful HTTP requests.",
		},
		[]string{"route", "status"},
	)

	duration := prometheus.NewHistogramVec(
		prometheus.HistogramOpts{
			Name: "ce1_http_request_duration_seconds",
			Help: "HTTP request duration.",
		},
		[]string{"route"},
	)

	registry := prometheus.NewRegistry()
	registry.MustRegister(failures, duration)

	return &HTTPMetrics{
		failures: failures,
		duration: duration,
	}, registry
}

func (m *HTTPMetrics) Complete(route string, status int, duration time.Duration) {
	if m == nil {
		return
	}
	if status < 200 || status >= 300 {
		m.failures.WithLabelValues(route, strconv.Itoa(status)).Inc()
	}
	m.duration.WithLabelValues(route).Observe(duration.Seconds()) 
}

func (o *Observability) Metrics() *HTTPMetrics {
	if o == nil {
		return nil
	}
	return o.metrics
}

func InitObservability(ctx context.Context, logger *slog.Logger, metricsAddr string) *Observability {
	metrics, registry := newHTTPMetrics()

	observability := &Observability{metrics: metrics}

	exporter, err := otlptracehttp.New(ctx, otlptracehttp.WithTimeout(2*time.Second), otlptracehttp.WithRetry(otlptracehttp.RetryConfig{Enabled: false}))
	if err != nil {
		logger.Warn("tracing unavailable", "error", err)
	} else {
		traceProvRes := sdktrace.WithResource(resource.NewSchemaless(attribute.String("service.name", "ce1-api")))
		provider := sdktrace.NewTracerProvider(traceProvRes, sdktrace.WithBatcher(exporter))
		otel.SetTracerProvider(provider)
	}
	otel.SetTextMapPropagator(propagation.TraceContext{})
	listener, err := net.Listen("tcp", metricsAddr)
	if err != nil {
		logger.Warn("metrics unavailable", "address", metricsAddr, "error", err)
		return observability
	}

	mux := http.NewServeMux()
	mux.Handle("GET /metrics", promhttp.HandlerFor(registry, promhttp.HandlerOpts{}))

	go func() {
		if err := http.Serve(listener, mux); err != nil {
			logger.Warn("metrics server stopped", "error", err)
		}
	}()
	return observability
}
