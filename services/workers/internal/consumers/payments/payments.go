package payments

import (
	"context"
	"errors"
	"log/slog"

	"github.com/kunalPisolkar24/detectAI/services/workers/internal/consumers/contracts"
	"github.com/kunalPisolkar24/detectAI/services/workers/internal/platform/usersclient"
)

// Payments ingests payment events into the users service.
type Payments struct {
	client      *usersclient.Client
	environment string
}

func NewPayments(client *usersclient.Client, environment string) *Payments {
	return &Payments{client: client, environment: environment}
}

func (p *Payments) Name() string { return consumerName }

// Handle acks permanently invalid messages instead of returning them for
// redelivery: an unmappable message, or one users rejected as structurally
// invalid, fails identically on every retry and would otherwise block its
// FIFO group until the receive budget sends it to the DLQ.
func (p *Payments) Handle(ctx context.Context, msg contracts.Message) error {
	request, err := mapMessage(msg, p.environment)
	if err != nil {
		slog.Warn("payments: dropping unmappable message", "message_id", msg.ID, "error", err)
		return nil
	}
	_, err = p.client.IngestEvent(ctx, request)
	if errors.Is(err, usersclient.ErrInvalidArgument) {
		slog.Warn("payments: dropping event rejected as invalid by users",
			"message_id", msg.ID, "event_id", request.EventID, "error", err)
		return nil
	}
	return err
}
