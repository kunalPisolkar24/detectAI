// Package paddle is the Paddle webhook ingress face.
package paddle

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

	"github.com/kunalPisolkar24/detectAI/services/payment-webhook/internal/platform/events"
	"github.com/kunalPisolkar24/detectAI/services/payment-webhook/internal/platform/observability"
	"github.com/kunalPisolkar24/detectAI/services/payment-webhook/internal/platform/queue"
	"github.com/kunalPisolkar24/detectAI/services/payment-webhook/internal/platform/validator"
)

// Handler is the ingress face: bounded read, signature verify, envelope gate, one enqueue (NFR-8).
type Handler struct {
	verifier  *validator.Paddle
	maxBody   int64
	publish   *queue.Service
	telemetry observability.Telemetry
	logger    *zap.Logger
}

func New(deps Dependencies) *Handler {
	logger := deps.Logger
	if logger == nil {
		logger = zap.NewNop()
	}
	return &Handler{
		verifier:  deps.Verifier,
		maxBody:   deps.MaxBody,
		publish:   deps.Publisher,
		telemetry: deps.Telemetry,
		logger:    logger,
	}
}

func (h *Handler) Handle(c *gin.Context) {
	body, err := validator.ReadBounded(c.Request.Body, h.maxBody)
	if err != nil {
		h.respondReadError(c, err)
		return
	}
	if h.verifier.Verify(c.GetHeader(paddleSignatureHeader), body) != nil {
		h.telemetry.RecordInvalidSignature()
		observability.FromContext(c.Request.Context(), h.logger).Warn("paddle webhook signature rejected")
		c.JSON(http.StatusUnauthorized, gin.H{"error": msgUnauthorized})
		return
	}
	// Presence only: unknown event types and arbitrary data still queue (FR-7).
	issues := validator.CheckEnvelope(body)
	if len(issues.Missing) > 0 {
		h.telemetry.RecordEnvelopeRejection(strings.Join(issues.Missing, ","))
		observability.FromContext(c.Request.Context(), h.logger).Warn("paddle webhook envelope rejected",
			zap.String("missing", strings.Join(issues.Missing, ",")))
		c.JSON(http.StatusUnprocessableEntity, gin.H{
			"error":   msgPayloadRejected,
			"missing": issues.Missing,
		})
		return
	}
	event := events.ParseEvent(body)
	h.telemetry.RecordReceived(event.Type)
	if event.Type == events.UnknownEventType {
		h.telemetry.RecordUnknownEventType()
	}
	for _, advisory := range issues.Advisory {
		h.telemetry.RecordEnvelopeAdvisory(observability.AdvisoryReason(advisory))
	}
	ctx, end := h.telemetry.TrackProcessing(c.Request.Context(), event.Type, event.ID)
	defer end()
	start := time.Now()
	publishErr := h.publish.Publish(ctx, body)
	h.telemetry.RecordPublish(event.Type, publishStatus(publishErr), time.Since(start))
	h.publishResponse(c, publishErr)
}

// publishStatus partitions the publish outcome; the deadline alone is the timeout verdict.
func publishStatus(err error) observability.PublishStatus {
	switch {
	case err == nil:
		return observability.PublishSuccess
	case errors.Is(err, queue.ErrDeadlineExceeded):
		return observability.PublishTimeout
	default:
		return observability.PublishError
	}
}
