package payments

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/kunalPisolkar24/detectAI/services/scheduler/internal/jobs/contracts"
	"github.com/kunalPisolkar24/detectAI/services/scheduler/internal/platform/usersclient"
)

const paymentSweepPath = "/users.v1.PaymentWorkerService/Sweep"

// PaymentSweep cancels subscriptions whose current period has ended.
type PaymentSweep struct{}

func (PaymentSweep) Name() string { return contracts.PaymentSweepName }

func (PaymentSweep) Run(ctx context.Context, client *usersclient.Client, params contracts.Parameters) (contracts.Result, error) {
	request := struct {
		Environment string `json:"environment"`
		BatchLimit  int    `json:"batchLimit"`
		SweepTime   string `json:"sweepTime"`
	}{
		Environment: params.SweepEnvironment,
		BatchLimit:  params.PaymentSweepBatchLimit,
		SweepTime:   time.Now().UTC().Format(time.RFC3339Nano),
	}

	raw, err := client.Post(ctx, paymentSweepPath, request)
	if err != nil {
		return contracts.Result{}, err
	}
	var response struct {
		Canceled int `json:"canceled"`
	}
	if err := json.Unmarshal(raw, &response); err != nil {
		return contracts.Result{}, fmt.Errorf("users: decode %s response: %w", paymentSweepPath, err)
	}
	return contracts.Result{Canceled: response.Canceled}, nil
}
