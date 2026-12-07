package otel

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"time"

	"github.com/gin-gonic/gin"
	otelgin "go.opentelemetry.io/contrib/instrumentation/github.com/gin-gonic/gin/otelgin"
	"go.opentelemetry.io/otel/attribute"
	otelmetric "go.opentelemetry.io/otel/metric"
	oteltrace "go.opentelemetry.io/otel/trace"

	"github.com/kunalPisolkar24/detectAI/services/scheduler/internal/platform/observability"
	"github.com/kunalPisolkar24/detectAI/services/scheduler/internal/platform/observability/adapters"
)

// Instrument names are frozen; a rename is a dashboard/alert migration, not an edit.
const (
	InstrumentJobs               = "scheduler_jobs_total"
	InstrumentDuration           = "scheduler_job_duration_seconds"
	InstrumentFailures           = "scheduler_job_failures_total"
	InstrumentDownstreamRequests = "scheduler_downstream_requests_total"
	InstrumentDownstreamDuration = "scheduler_downstream_duration_seconds"
)

// TelemetryService realizes the Telemetry seam on the started SDK providers.
type TelemetryService struct {
	serviceName string
	traces      *adapters.TracesAdapter
	metrics     *adapters.MetricsAdapter
	logs        *adapters.LogsAdapter

	tracer             oteltrace.Tracer
	jobs               otelmetric.Int64Counter
	duration           otelmetric.Float64Histogram
	failures           otelmetric.Int64Counter
	downstreamRequests otelmetric.Int64Counter
	downstreamDuration otelmetric.Float64Histogram
}

var _ observability.Telemetry = (*TelemetryService)(nil)

func newTelemetryService(serviceName string, traces *adapters.TracesAdapter, metrics *adapters.MetricsAdapter, logs *adapters.LogsAdapter) (*TelemetryService, error) {
	meter, err := metrics.Meter()
	if err != nil {
		return nil, err
	}
	s := &TelemetryService{serviceName: serviceName, traces: traces, metrics: metrics, logs: logs}
	counters := map[string]*otelmetric.Int64Counter{
		InstrumentJobs:               &s.jobs,
		InstrumentFailures:           &s.failures,
		InstrumentDownstreamRequests: &s.downstreamRequests,
	}
	for name, counter := range counters {
		if *counter, err = meter.Int64Counter(name); err != nil {
			return nil, fmt.Errorf("observability: %s: %w", name, err)
		}
	}
	histograms := map[string]*otelmetric.Float64Histogram{
		InstrumentDuration:           &s.duration,
		InstrumentDownstreamDuration: &s.downstreamDuration,
	}
	for name, histogram := range histograms {
		if *histogram, err = meter.Float64Histogram(name); err != nil {
			return nil, fmt.Errorf("observability: %s: %w", name, err)
		}
	}
	s.tracer = s.traces.Provider().Tracer(s.serviceName)
	return s, nil
}

// TrackJob opens the app span that frames one execution.
func (s *TelemetryService) TrackJob(ctx context.Context, job string) (context.Context, func()) {
	ctx, span := s.tracer.Start(ctx, "job", oteltrace.WithAttributes(attribute.String("job", job)))
	return ctx, func() { span.End() }
}

func (s *TelemetryService) RecordJob(job, status string, duration time.Duration) {
	labels := otelmetric.WithAttributes(
		attribute.String("job", job),
		attribute.String("status", status),
	)
	s.jobs.Add(context.Background(), 1, labels)
	s.duration.Record(context.Background(), duration.Seconds(), labels)
}

func (s *TelemetryService) RecordFailure(job, reason string) {
	s.failures.Add(context.Background(), 1, otelmetric.WithAttributes(
		attribute.String("job", job),
		attribute.String("reason", reason),
	))
}

func (s *TelemetryService) RecordDownstream(procedure, code string, duration time.Duration) {
	s.downstreamRequests.Add(context.Background(), 1, otelmetric.WithAttributes(
		attribute.String("procedure", procedure),
		attribute.String("code", code),
	))
	s.downstreamDuration.Record(context.Background(), duration.Seconds(),
		otelmetric.WithAttributes(attribute.String("procedure", procedure)))
}

// Flush pushes pending telemetry without tearing the providers down.
func (s *TelemetryService) Flush(ctx context.Context) error {
	drain, cancel := context.WithTimeout(ctx, adapters.FlushTimeout)
	defer cancel()
	return errors.Join(s.traces.Flush(drain), s.metrics.Flush(drain), s.logs.Flush(drain))
}

// Shutdown drains each adapter and restores the plain stdout handler without failing the process.
func (s *TelemetryService) Shutdown(ctx context.Context) error {
	err := errors.Join(s.traces.Shutdown(ctx), s.metrics.Shutdown(ctx), s.logs.Shutdown(ctx))
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))
	return err
}

// InstrumentEngine joins otelgin; its route spans frame every app span.
func (s *TelemetryService) InstrumentEngine(engine *gin.Engine) {
	engine.Use(otelgin.Middleware(s.serviceName, otelgin.WithTracerProvider(s.traces.Provider())))
}
