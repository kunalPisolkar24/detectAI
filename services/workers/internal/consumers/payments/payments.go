package payments

import (
	"context"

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

func (p *Payments) Name() string { return "payments" }

func (p *Payments) Handle(ctx context.Context, msg contracts.Message) error {
	request, err := mapMessage(msg, p.environment)
	if err != nil {
		return err
	}
	_, err = p.client.IngestEvent(ctx, request)
	return err
}
