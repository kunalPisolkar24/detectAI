package otel

import (
	"context"
	"errors"
	"fmt"
	"time"

	"go.uber.org/zap"

	"github.com/gin-gonic/gin"
	otelgin "go.opentelemetry.io/contrib/instrumentation/github.com/gin-gonic/gin/otelgin"
	"go.opentelemetry.io/otel/attribute"
	otelmetric "go.opentelemetry.io/otel/metric"
	oteltrace "go.opentelemetry.io/otel/trace"

	"github.com/kunalPisolkar24/detectAI/services/payment-webhook/internal/platform/observability"
	"github.com/kunalPisolkar24/detectAI/services/payment-webhook/internal/platform/observability/adapters"
)

// TelemetryService realizes the Telemetry seam on the started SDK providers.
type TelemetryService struct {
	serviceName string
	traces      *adapters.TracesAdapter
	metrics     *adapters.MetricsAdapter
	logs        *adapters.LogsAdapter
	plainLogger *zap.Logger

	tracer             oteltrace.Tracer
	received           otelmetric.Int64Counter
	published          otelmetric.Int64Counter
	invalidSignatures  otelmetric.Int64Counter
	unknownEventType   otelmetric.Int64Counter
	bodyErrors         otelmetric.Int64Counter
	envelopeRejections otelmetric.Int64Counter
	envelopeAdvisories otelmetric.Int64Counter
	enqueueDuration    otelmetric.Float64Histogram
}

var _ observability.Telemetry = (*TelemetryService)(nil)

func newTelemetryService(serviceName string, traces *adapters.TracesAdapter, metrics *adapters.MetricsAdapter, logs *adapters.LogsAdapter, plainLogger *zap.Logger) (*TelemetryService, error) {
	meter, err := metrics.Meter()
	if err != nil {
		return nil, err
	}
	s := &TelemetryService{serviceName: serviceName, traces: traces, metrics: metrics, logs: logs, plainLogger: plainLogger}
	counters := map[string]*otelmetric.Int64Counter{
		InstrumentReceived:           &s.received,
		InstrumentPublished:          &s.published,
		InstrumentInvalidSignatures:  &s.invalidSignatures,
		InstrumentUnknownEventType:   &s.unknownEventType,
		InstrumentBodyErrors:         &s.bodyErrors,
		InstrumentEnvelopeRejections: &s.envelopeRejections,
		InstrumentEnvelopeAdvisories: &s.envelopeAdvisories,
	}
	for name, counter := range counters {
		if *counter, err = meter.Int64Counter(name); err != nil {
			return nil, fmt.Errorf("observability: %s: %w", name, err)
		}
	}
	if s.enqueueDuration, err = meter.Float64Histogram(InstrumentEnqueueDuration); err != nil {
		return nil, fmt.Errorf("observability: %s: %w", InstrumentEnqueueDuration, err)
	}
	s.tracer = s.traces.Provider().Tracer(s.serviceName)
	return s, nil
}

// TrackProcessing opens the app span under the otelgin route span.
func (s *TelemetryService) TrackProcessing(ctx context.Context, eventType, eventID string) (context.Context, func()) {
	ctx, span := s.tracer.Start(ctx, spanProcess, oteltrace.WithAttributes(
		attribute.String(attrEventType, eventType),
		attribute.String(attrEventID, eventID),
	))
	return ctx, func() { span.End() }
}

func (s *TelemetryService) RecordBodyError(reason Reason) {
	s.bodyErrors.Add(context.Background(), 1,
		otelmetric.WithAttributes(attribute.String(attrReason, string(reason))))
}

func (s *TelemetryService) RecordInvalidSignature() {
	s.invalidSignatures.Add(context.Background(), 1)
}

func (s *TelemetryService) RecordEnvelopeRejection(reason string) {
	s.envelopeRejections.Add(context.Background(), 1,
		otelmetric.WithAttributes(attribute.String(attrReason, reason)))
}

func (s *TelemetryService) RecordEnvelopeAdvisory(reason AdvisoryReason) {
	s.envelopeAdvisories.Add(context.Background(), 1,
		otelmetric.WithAttributes(attribute.String(attrReason, string(reason))))
}

func (s *TelemetryService) RecordReceived(eventType string) {
	s.received.Add(context.Background(), 1,
		otelmetric.WithAttributes(attribute.String(attrEventType, eventType)))
}

func (s *TelemetryService) RecordUnknownEventType() {
	s.unknownEventType.Add(context.Background(), 1)
}

// RecordPublish partitions the outcome and times it under one status label.
func (s *TelemetryService) RecordPublish(eventType string, status PublishStatus, duration time.Duration) {
	labels := otelmetric.WithAttributes(
		attribute.String(attrEventType, eventType),
		attribute.String(attrStatus, string(status)),
	)
	s.published.Add(context.Background(), 1, labels)
	s.enqueueDuration.Record(context.Background(), duration.Seconds(), labels)
}

// Shutdown drains each adapter and restores the plain stdout logger without failing the process.
func (s *TelemetryService) Shutdown(ctx context.Context) error {
	err := errors.Join(s.traces.Shutdown(ctx), s.metrics.Shutdown(ctx), s.logs.Shutdown(ctx))
	if s.plainLogger != nil {
		zap.ReplaceGlobals(s.plainLogger)
	}
	return err
}

// InstrumentEngine joins otelgin; its route spans frame every app span.
func (s *TelemetryService) InstrumentEngine(engine *gin.Engine) {
	engine.Use(otelgin.Middleware(s.serviceName, otelgin.WithTracerProvider(s.traces.Provider())))
}
