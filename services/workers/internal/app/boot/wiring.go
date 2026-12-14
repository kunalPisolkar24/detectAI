// Package boot assembles and runs the workers service.
package boot

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"strconv"

	"github.com/kunalPisolkar24/detectAI/services/workers/internal/config"
	"github.com/kunalPisolkar24/detectAI/services/workers/internal/consumers"
	"github.com/kunalPisolkar24/detectAI/services/workers/internal/consumers/contracts"
	"github.com/kunalPisolkar24/detectAI/services/workers/internal/consumers/payments"
	"github.com/kunalPisolkar24/detectAI/services/workers/internal/platform/observability"
	"github.com/kunalPisolkar24/detectAI/services/workers/internal/platform/observability/otel"
	"github.com/kunalPisolkar24/detectAI/services/workers/internal/platform/usersclient"
)

// Core is the dependency set both entrypoints share.
type Core struct {
	Registry *consumers.Registry
	Payments contracts.Consumer
	Obs      observability.Telemetry
}

// newCore is the single composition point for the dev and Lambda entrypoints.
// Adding a worker means registering its consumer under its queue ARN here.
func newCore(ctx context.Context, cfg config.Config, flick string, lifecycle *Lifecycle) (*Core, error) {
	obs, err := BootObservability(cfg, flick, lifecycle)
	if err != nil {
		return nil, fmt.Errorf("boot: observability: %w", err)
	}
	client := usersclient.New(usersclient.Dependencies{
		BaseURL:   cfg.UsersBaseURL,
		APIKey:    cfg.UsersAPIKey,
		Telemetry: obs,
	})
	paymentsConsumer := payments.NewPayments(client, cfg.PaddleEnvironment)
	registry := consumers.NewRegistry(map[string]contracts.Consumer{
		cfg.PaymentsQueueARN: paymentsConsumer,
	})
	return &Core{Registry: registry, Payments: paymentsConsumer, Obs: obs}, nil
}

// BootObservability installs structured JSON logging and registers the drain.
func BootObservability(cfg config.Config, flick string, lifecycle *Lifecycle) (observability.Telemetry, error) {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))
	obs, err := otel.Boot(otel.Config{
		Endpoint:       cfg.OTelEndpoint,
		LicenseKey:     cfg.NewRelicKey,
		ServiceName:    cfg.OTelName,
		ServiceVersion: cfg.OTelVersion,
		SampleRatio:    cfg.OTelSampleRatio,
	}, flick)
	if err != nil {
		return nil, err
	}
	if lifecycle != nil {
		lifecycle.Add("observability drain incomplete", telemetryBudget, obs.Shutdown)
	}
	return obs, nil
}

// NewHTTPServer binds the dev probe surface.
func NewHTTPServer(cfg config.Config, handler http.Handler) *http.Server {
	return &http.Server{
		Addr:    ":" + strconv.Itoa(cfg.Port),
		Handler: handler,
	}
}
