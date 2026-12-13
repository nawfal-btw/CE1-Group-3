// Package support defines technology-neutral telemetry contracts.
package support

import (
	"context"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
)

// HTTPMetrics records request latency and failed request origins.
type HTTPMetrics struct {
	failures metric.Int64Counter
	duration metric.Float64Histogram
}

func NewMetrics(meter metric.Meter) (*HTTPMetrics, error) {
	failures, err := meter.Int64Counter("http.server.request.failure.count")
	if err != nil {
		return nil, err
	}
	duration, err := meter.Float64Histogram("http.server.request.duration", metric.WithUnit("s"))
	if err != nil {
		return nil, err
	}
	return &HTTPMetrics{failures: failures, duration: duration}, nil
}

func (m *HTTPMetrics) Complete(ctx context.Context, route string, status int, duration time.Duration) {
	if m == nil {
		return
	}
	if status < 200 || status >= 300 {
		m.failures.Add(ctx, 1, metric.WithAttributes(attribute.String("http.route", route)))
	}
	m.duration.Record(ctx, duration.Seconds())
}
