// Package support contains adapters shared by the application boundaries.
package support

import (
	"context"
	"log/slog"
	"strconv"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/otlp/otlpmetric/otlpmetrichttp"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/propagation"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
)

type Observability struct {
	metrics *HTTPMetrics
}

type HTTPMetrics struct {
	failures metric.Int64Counter
	duration metric.Float64Histogram
}

func newHTTPMetrics(meter metric.Meter) (*HTTPMetrics, error) {
	failures, err := meter.Int64Counter("ce1_http_request_failures", metric.WithDescription("failed HTTP requests."))
	if err != nil {
		return nil, err
	}
	duration, err := meter.Float64Histogram(
		"ce1_http_request_duration",
		metric.WithDescription("HTTP request duration."),
		metric.WithUnit("ms"))

	if err != nil {
		return nil, err
	}
	return &HTTPMetrics{
		failures: failures,
		duration: duration,
	}, nil
}

func (m *HTTPMetrics) Complete(route string, status int, duration time.Duration) {
	if m == nil {
		return
	}
	ctx := context.Background()
	routeAttribute := attribute.String("route", route)

	if status < 200 || status >= 300 {
		inc := metric.WithAttributes(routeAttribute, attribute.String("status", strconv.Itoa(status)))
		m.failures.Add(ctx, 1, inc)
	}
	m.duration.Record(ctx, duration.Seconds(), metric.WithAttributes(routeAttribute))
}

func (o *Observability) Metrics() *HTTPMetrics {
	if o == nil {
		return nil
	}
	return o.metrics
}

func InitObservability(ctx context.Context, logger *slog.Logger) *Observability {
	observability := &Observability{}

	res := resource.NewSchemaless(
		attribute.String("service.name", "ce1-api"),
	)
	traceExporter, err := otlptracehttp.New(ctx)
	if err != nil {
		logger.Warn("tracing unavailable", "error", err)
	} else {
		traceProvider := sdktrace.NewTracerProvider(
			sdktrace.WithResource(res),
			sdktrace.WithBatcher(traceExporter),
		)
		otel.SetTracerProvider(traceProvider)
	}
	metricExporter, err := otlpmetrichttp.New(ctx)
	if err != nil {
		logger.Warn("metrics unavailable", "error", err)
	} else {
		meterProvider := sdkmetric.NewMeterProvider(
			sdkmetric.WithResource(res),
			sdkmetric.WithReader(sdkmetric.NewPeriodicReader(metricExporter)))
		otel.SetMeterProvider(meterProvider)

		metrics, err := newHTTPMetrics(otel.Meter("ce1-api"))
		if err != nil {
			logger.Warn("metrics unavailable", "error", err)
		} else {
			observability.metrics = metrics
		}
	}
	otel.SetTextMapPropagator(propagation.TraceContext{})
	return observability
}
