// Package processor runs one batch through a consumer sequentially,
// preserving per-group FIFO order, and returns the failed message IDs.
package processor

import (
	"context"
	"log/slog"
	"time"

	"github.com/kunalPisolkar24/detectAI/services/workers/internal/consumers/contracts"
)

// Process handles messages in order; a failure never stops the batch.
func Process(ctx context.Context, consumer contracts.Consumer, msgs []contracts.Message, timeout time.Duration) []string {
	var failed []string
	for _, msg := range msgs {
		msgCtx := ctx
		var cancel context.CancelFunc
		if timeout > 0 {
			msgCtx, cancel = context.WithTimeout(ctx, timeout)
		}
		err := consumer.Handle(msgCtx, msg)
		if cancel != nil {
			cancel()
		}
		if err != nil {
			slog.Warn("processor: message failed", "consumer", consumer.Name(), "message_id", msg.ID, "error", err)
			failed = append(failed, msg.ID)
		}
	}
	return failed
}
