package payments

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/kunalPisolkar24/detectAI/services/scheduler/internal/jobs/contracts"
	"github.com/kunalPisolkar24/detectAI/services/scheduler/internal/platform/usersclient"
)

const paymentBatchPath = "/users.v1.PaymentWorkerService/ProcessBatch"

// PaymentBatch asks users to claim and process one batch of payment events.
type PaymentBatch struct{}

func (PaymentBatch) Name() string { return contracts.PaymentBatchName }

func (PaymentBatch) Run(ctx context.Context, client *usersclient.Client, params contracts.Parameters) (contracts.Result, error) {
	request := struct {
		BatchLimit int    `json:"batchLimit"`
		Lease      string `json:"lease"`
	}{
		BatchLimit: params.PaymentBatchLimit,
		Lease:      protoDuration(params.PaymentBatchLease),
	}

	raw, err := client.Post(ctx, paymentBatchPath, request)
	if err != nil {
		return contracts.Result{}, err
	}
	var response struct {
		Applied  int `json:"applied"`
		Stale    int `json:"stale"`
		Ignored  int `json:"ignored"`
		Retried  int `json:"retried"`
		Orphaned int `json:"orphaned"`
	}
	if err := json.Unmarshal(raw, &response); err != nil {
		return contracts.Result{}, fmt.Errorf("users: decode %s response: %w", paymentBatchPath, err)
	}
	return contracts.Result{
		Applied:  response.Applied,
		Stale:    response.Stale,
		Ignored:  response.Ignored,
		Retried:  response.Retried,
		Orphaned: response.Orphaned,
	}, nil
}
