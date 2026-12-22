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

// engineInstrumenter is what the wired build carries so Wire can type-switch.
type engineInstrumenter interface {
	InstrumentEngine(*gin.Engine)
}
