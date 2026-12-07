package observability

import (
	"context"
	"time"
)

// NullTelemetry is the disabled boot for an unset OTEL_EXPORTER_OTLP_ENDPOINT.
type NullTelemetry struct{}

var _ Telemetry = NullTelemetry{}

func (NullTelemetry) TrackJob(ctx context.Context, _ string) (context.Context, func()) {
	return ctx, func() {}
}

func (NullTelemetry) RecordJob(string, string, time.Duration)        {}
func (NullTelemetry) RecordFailure(string, string)                   {}
func (NullTelemetry) RecordDownstream(string, string, time.Duration) {}

func (NullTelemetry) Flush(context.Context) error    { return nil }
func (NullTelemetry) Shutdown(context.Context) error { return nil }
