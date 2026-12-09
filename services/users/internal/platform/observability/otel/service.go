package otel

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	otelgin "go.opentelemetry.io/contrib/instrumentation/github.com/gin-gonic/gin/otelgin"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	otelmetric "go.opentelemetry.io/otel/metric"
	oteltrace "go.opentelemetry.io/otel/trace"

	"github.com/kunalPisolkar24/detectAI/services/users/internal/platform/observability"
	"github.com/kunalPisolkar24/detectAI/services/users/internal/platform/observability/adapters"
)

type (
	RPCStatus       = observability.RPCStatus
	CacheResult     = observability.CacheResult
	DatastoreResult = observability.DatastoreResult
)

const (
	RPCStatusOK       = observability.RPCStatusOK
	RPCStatusInternal = observability.RPCStatusInternal
)

// Instrument names are frozen; a rename is a dashboard/alert migration, not an edit.
const (
	InstrumentRPCRequests         = "users_rpc_requests_total"
	InstrumentRPCErrors           = "users_rpc_errors_total"
	InstrumentRPCDuration         = "users_rpc_duration_seconds"
	InstrumentCacheOperations     = "users_cache_operations_total"
	InstrumentCacheDuration       = "users_cache_operation_duration_seconds"
	InstrumentDatastoreOperations = "users_datastore_operations_total"
	InstrumentDatastoreDuration   = "users_datastore_operation_duration_seconds"
	InstrumentRateLimitRefusals   = "users_rate_limit_refusals_total"
	InstrumentAuthRefusals        = "users_auth_refusals_total"
	InstrumentDownstreamRequests  = "users_downstream_requests_total"
	InstrumentDownstreamDuration  = "users_downstream_duration_seconds"
	InstrumentUsageLimitRefusals  = "users_usage_limit_refusals_total"
	InstrumentUsageCharges        = "users_usage_charges_total"
	InstrumentPaymentEvents       = "users_payment_events_total"
)

const (
	attributeRPCSystem    = "rpc.system"
	attributeRPCService   = "rpc.service"
	attributeRPCMethod    = "rpc.method"
	attributeRPCErrorCode = "rpc.connect_rpc.error_code"

	rpcSystemConnectRPC = "connect_rpc"
)

type TelemetryService struct {
	serviceName string
	traces      *adapters.TracesAdapter
	metrics     *adapters.MetricsAdapter
	logs        *adapters.LogsAdapter

	tracer              oteltrace.Tracer
	rpcRequests         otelmetric.Int64Counter
	rpcErrors           otelmetric.Int64Counter
	rpcDuration         otelmetric.Float64Histogram
	cacheOperations     otelmetric.Int64Counter
	cacheDuration       otelmetric.Float64Histogram
	datastoreOperations otelmetric.Int64Counter
	datastoreDuration   otelmetric.Float64Histogram
	rateLimitRefusals   otelmetric.Int64Counter
	authRefusals        otelmetric.Int64Counter
	downstreamRequests  otelmetric.Int64Counter
	downstreamDuration  otelmetric.Float64Histogram
	usageLimitRefusals  otelmetric.Int64Counter
	usageCharges        otelmetric.Int64Counter
	paymentEvents       otelmetric.Int64Counter
}

var _ observability.Telemetry = (*TelemetryService)(nil)

func newTelemetryService(serviceName string, traces *adapters.TracesAdapter, metrics *adapters.MetricsAdapter, logs *adapters.LogsAdapter) (*TelemetryService, error) {
	meter, err := metrics.Meter()
	if err != nil {
		return nil, err
	}
	s := &TelemetryService{serviceName: serviceName, traces: traces, metrics: metrics, logs: logs}
	counters := map[string]*otelmetric.Int64Counter{
		InstrumentRPCRequests:         &s.rpcRequests,
		InstrumentRPCErrors:           &s.rpcErrors,
		InstrumentCacheOperations:     &s.cacheOperations,
		InstrumentDatastoreOperations: &s.datastoreOperations,
		InstrumentRateLimitRefusals:   &s.rateLimitRefusals,
		InstrumentAuthRefusals:        &s.authRefusals,
		InstrumentDownstreamRequests:  &s.downstreamRequests,
		InstrumentUsageLimitRefusals:  &s.usageLimitRefusals,
		InstrumentUsageCharges:        &s.usageCharges,
		InstrumentPaymentEvents:       &s.paymentEvents,
	}
	for name, counter := range counters {
		if *counter, err = meter.Int64Counter(name); err != nil {
			return nil, fmt.Errorf("observability: %s: %w", name, err)
		}
	}
	histograms := map[string]*otelmetric.Float64Histogram{
		InstrumentRPCDuration:        &s.rpcDuration,
		InstrumentCacheDuration:      &s.cacheDuration,
		InstrumentDatastoreDuration:  &s.datastoreDuration,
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

func (s *TelemetryService) TrackRPC(ctx context.Context, procedure string) (context.Context, func(RPCStatus)) {
	ctx, span := s.tracer.Start(ctx, strings.TrimPrefix(procedure, "/"), oteltrace.WithAttributes(
		attribute.String(attributeRPCSystem, rpcSystemConnectRPC),
		attribute.String(attributeRPCService, serviceOf(procedure)),
		attribute.String(attributeRPCMethod, methodOf(procedure)),
	))
	return ctx, func(status RPCStatus) {
		if status != RPCStatusOK {
			span.SetStatus(codes.Error, string(status))
			span.SetAttributes(attribute.String(attributeRPCErrorCode, string(status)))
		}
		span.End()
	}
}

func (s *TelemetryService) RecordRPC(procedure string, code RPCStatus, duration time.Duration) {
	method := methodOf(procedure)
	s.rpcRequests.Add(context.Background(), 1, otelmetric.WithAttributes(
		attribute.String("procedure", method),
		attribute.String("code", string(code)),
	))
	if code != RPCStatusOK {
		s.rpcErrors.Add(context.Background(), 1, otelmetric.WithAttributes(
			attribute.String("procedure", method),
			attribute.String("code", string(code)),
		))
	}
	s.rpcDuration.Record(context.Background(), duration.Seconds(),
		otelmetric.WithAttributes(attribute.String("procedure", method)))
}

func (s *TelemetryService) RecordCacheOp(operation string, result CacheResult, duration time.Duration) {
	s.cacheOperations.Add(context.Background(), 1, otelmetric.WithAttributes(
		attribute.String("operation", operation),
		attribute.String("result", string(result)),
	))
	s.cacheDuration.Record(context.Background(), duration.Seconds(),
		otelmetric.WithAttributes(attribute.String("operation", operation)))
}

func (s *TelemetryService) RecordDatastoreOp(operation string, result DatastoreResult, duration time.Duration) {
	s.datastoreOperations.Add(context.Background(), 1, otelmetric.WithAttributes(
		attribute.String("operation", operation),
		attribute.String("result", string(result)),
	))
	s.datastoreDuration.Record(context.Background(), duration.Seconds(),
		otelmetric.WithAttributes(attribute.String("operation", operation)))
}

func (s *TelemetryService) RecordRateLimitRefusal(scope string) {
	s.rateLimitRefusals.Add(context.Background(), 1,
		otelmetric.WithAttributes(attribute.String("scope", scope)))
}

func (s *TelemetryService) RecordAuthRefusal(reason string) {
	s.authRefusals.Add(context.Background(), 1,
		otelmetric.WithAttributes(attribute.String("reason", reason)))
}

func (s *TelemetryService) RecordDownstream(service, procedure, code string, duration time.Duration) {
	s.downstreamRequests.Add(context.Background(), 1, otelmetric.WithAttributes(
		attribute.String("service", service),
		attribute.String("procedure", procedure),
		attribute.String("code", code),
	))
	s.downstreamDuration.Record(context.Background(), duration.Seconds(), otelmetric.WithAttributes(
		attribute.String("service", service),
		attribute.String("procedure", procedure),
	))
}

func (s *TelemetryService) RecordUsageRefusal() {
	s.usageLimitRefusals.Add(context.Background(), 1)
}

func (s *TelemetryService) RecordUsageCharge(premium bool) {
	s.usageCharges.Add(context.Background(), 1,
		otelmetric.WithAttributes(attribute.Bool("premium", premium)))
}

func (s *TelemetryService) RecordPaymentEventOutcome(outcome string) {
	s.paymentEvents.Add(context.Background(), 1,
		otelmetric.WithAttributes(attribute.String("outcome", outcome)))
}

func (s *TelemetryService) InstrumentEngine(engine *gin.Engine) {
	engine.Use(otelgin.Middleware(s.serviceName, otelgin.WithTracerProvider(s.traces.Provider())))
}

func (s *TelemetryService) Shutdown(ctx context.Context) error {
	err := errors.Join(s.traces.Shutdown(ctx), s.metrics.Shutdown(ctx), s.logs.Shutdown(ctx))
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))
	return err
}

func methodOf(procedure string) string {
	if index := strings.LastIndex(procedure, "/"); index >= 0 {
		return procedure[index+1:]
	}
	return procedure
}

func serviceOf(procedure string) string {
	if index := strings.LastIndex(procedure, "/"); index > 0 {
		return strings.TrimPrefix(procedure[:index], "/")
	}
	return ""
}
