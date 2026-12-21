package paddle

import (
	"errors"
	"fmt"
	"math"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

	"github.com/kunalPisolkar24/detectAI/services/payment-webhook/internal/platform/observability"
	"github.com/kunalPisolkar24/detectAI/services/payment-webhook/internal/platform/queue"
	"github.com/kunalPisolkar24/detectAI/services/payment-webhook/internal/platform/validator"
)

// respondReadError maps bounded-read failures to 413/400.
func (h *Handler) respondReadError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, validator.ErrBodyTooLarge):
		h.telemetry.RecordBodyError(observability.ReasonTooLarge)
		observability.FromContext(c.Request.Context(), h.logger).Warn("paddle webhook body beyond the read bound")
		c.JSON(http.StatusRequestEntityTooLarge,
			gin.H{"error": fmt.Sprintf(msgBodyTooLarge, h.maxBody)})
	case errors.Is(err, validator.ErrBodyMalformed):
		h.telemetry.RecordBodyError(observability.ReasonUnreadable)
		observability.FromContext(c.Request.Context(), h.logger).Warn("paddle webhook body unreadable")
		c.JSON(http.StatusBadRequest, gin.H{"error": msgBodyUnreadable})
	}
}

// publishResponse maps publish outcomes; Retry-After rounds the publish budget up to whole seconds.
func (h *Handler) publishResponse(c *gin.Context, err error) {
	switch {
	case err == nil:
		c.JSON(http.StatusOK, gin.H{"status": msgQueued})
	case errors.Is(err, queue.ErrEnqueueUnavailable), errors.Is(err, queue.ErrDeadlineExceeded):
		c.Header("Retry-After", strconv.Itoa(int(math.Ceil(h.publish.Budget().Seconds()))))
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": msgQueueUnavailable, "retryable": true})
	default:
		observability.FromContext(c.Request.Context(), h.logger).Error("payment event enqueue failed", zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": msgUnexpectedError})
	}
}
