// Package observability instruments the ingress face.
package observability

import (
	"context"
	"time"

	"github.com/gin-gonic/gin"
)

// Telemetry is the app-facing seam; no OTel import reaches it.
type Telemetry interface {
	TrackProcessing(ctx context.Context, eventType, eventID string) (context.Context, func())

	RecordBodyError(reason Reason)

	RecordInvalidSignature()

	RecordEnvelopeRejection(reason string)

	RecordEnvelopeAdvisory(reason AdvisoryReason)

	RecordReceived(eventType string)

	RecordUnknownEventType()

	RecordPublish(eventType string, status PublishStatus, duration time.Duration)

	// Shutdown drains spans, metrics, and logs; export leftovers never fail the process.
	Shutdown(ctx context.Context) error
}

// Reason is the payment_webhook_body_errors_total attribution vocabulary.
type Reason string

const (
	ReasonUnreadable Reason = "unreadable"
	ReasonTooLarge   Reason = "too_large"
)

// AdvisoryReason is the payment_webhook_envelope_advisories_total vocabulary.
type AdvisoryReason string

const (
	AdvisoryNotificationID AdvisoryReason = "notification_id"
	AdvisoryAddressableID  AdvisoryReason = "addressable_id"
)

// PublishStatus partitions the publish counter and the duration histogram.
type PublishStatus string

const (
	PublishSuccess PublishStatus = "success"
	PublishError   PublishStatus = "error"
	PublishTimeout PublishStatus = "timeout"
)

// Wire installs the route-span middleware on a wired boot; the null boot installs nothing.
func Wire(t Telemetry, engine *gin.Engine) {
	if instrumenter, ok := t.(engineInstrumenter); ok {
		instrumenter.InstrumentEngine(engine)
	}
}

// engineInstrumenter is what the wired build carries so Wire can type-switch.
type engineInstrumenter interface {
	InstrumentEngine(*gin.Engine)
}
