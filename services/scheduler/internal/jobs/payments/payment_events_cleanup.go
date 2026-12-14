package payments

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/kunalPisolkar24/detectAI/services/scheduler/internal/jobs/contracts"
	"github.com/kunalPisolkar24/detectAI/services/scheduler/internal/platform/usersclient"
)

const paymentEventsCleanupPath = "/users.v1.PaymentWorkerService/Cleanup"

// PaymentEventsCleanup deletes processed payment events older than the retention window.
type PaymentEventsCleanup struct{}

func (PaymentEventsCleanup) Name() string { return contracts.PaymentEventsCleanupName }

func (PaymentEventsCleanup) Run(ctx context.Context, client *usersclient.Client, params contracts.Parameters) (contracts.Result, error) {
	request := struct {
		OlderThan  string `json:"olderThan"`
		BatchLimit int    `json:"batchLimit"`
	}{
		OlderThan:  protoDuration(params.PaymentEventsOlderThan),
		BatchLimit: params.PaymentEventsCleanupLimit,
	}

	raw, err := client.Post(ctx, paymentEventsCleanupPath, request)
	if err != nil {
		return contracts.Result{}, err
	}
	var response struct {
		Deleted int `json:"deleted"`
	}
	if err := json.Unmarshal(raw, &response); err != nil {
		return contracts.Result{}, fmt.Errorf("users: decode %s response: %w", paymentEventsCleanupPath, err)
	}
	return contracts.Result{Deleted: response.Deleted}, nil
}
