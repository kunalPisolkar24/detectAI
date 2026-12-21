package otel

const (
	defaultServiceName    = "payment-webhook"
	defaultServiceVersion = "dev"
	defaultSampleRatio    = 1.0
)

// Instrument names are frozen; a rename is a dashboard/alert migration, not an edit.
const (
	InstrumentReceived           = "payment_webhooks_received_total"
	InstrumentPublished          = "payment_events_published_total"
	InstrumentInvalidSignatures  = "payment_webhook_signatures_invalid_total"
	InstrumentUnknownEventType   = "payment_webhooks_unknown_event_type_total"
	InstrumentBodyErrors         = "payment_webhook_body_errors_total"
	InstrumentEnvelopeRejections = "payment_webhook_envelope_rejections_total"
	InstrumentEnvelopeAdvisories = "payment_webhook_envelope_advisories_total"
	InstrumentEnqueueDuration    = "payment_events_enqueue_duration_seconds"
)

// New Relic's OTLP shaping: the ingest license key rides the api-key header,
// never a user key.
const (
	tracesSignal  = "/v1/traces"
	metricsSignal = "/v1/metrics"
	logsSignal    = "/v1/logs"
)

const NewRelicKeyHeader = "api-key"

const (
	attrReason    = "reason"
	attrEventType = "event_type"
	attrEventID   = "event_id"
	attrStatus    = "status"
)

const spanProcess = "process"
