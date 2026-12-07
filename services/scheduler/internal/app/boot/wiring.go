// Package boot assembles and runs the scheduler service.
package boot

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"strconv"
	"time"

	"github.com/kunalPisolkar24/detectAI/services/scheduler/internal/config"
	"github.com/kunalPisolkar24/detectAI/services/scheduler/internal/jobs"
	"github.com/kunalPisolkar24/detectAI/services/scheduler/internal/platform/observability"
	"github.com/kunalPisolkar24/detectAI/services/scheduler/internal/platform/observability/otel"
	"github.com/kunalPisolkar24/detectAI/services/scheduler/internal/platform/runner"
	"github.com/kunalPisolkar24/detectAI/services/scheduler/internal/platform/usersclient"
)

const telemetryBudget = 15 * time.Second

// Core is the dependency set both entrypoints share; there is no datastore or queue.
type Core struct {
	Runner *runner.Runner
	Obs    observability.Telemetry
}

// newCore is the single composition point for the dev and Lambda entrypoints.
func newCore(ctx context.Context, cfg config.Config, flick string, lifecycle *Lifecycle) (*Core, error) {
	obs, err := BootObservability(cfg, flick, lifecycle)
	if err != nil {
		return nil, fmt.Errorf("boot: observability: %w", err)
	}
	client := usersclient.New(cfg.UsersBaseURL, cfg.UsersAPIKey, obs)
	params := jobs.Parameters{
		SweepEnvironment:          config.EnvironmentFor(flick),
		SessionCleanupBatchLimit:  cfg.SessionCleanupBatchLimit,
		PaymentSweepBatchLimit:    cfg.PaymentSweepBatchLimit,
		PaymentEventsCleanupLimit: cfg.PaymentEventsCleanupLimit,
		PaymentEventsOlderThan:    cfg.PaymentEventsOlderThan,
		PaymentBatchLimit:         cfg.PaymentBatchLimit,
		PaymentBatchLease:         cfg.PaymentBatchLease,
	}
	return &Core{
		Runner: runner.New(client, jobs.NewRegistry(), params, obs, cfg.JobTimeout, cfg.PaymentBatchTimeout),
		Obs:    obs,
	}, nil
}

// BootObservability installs structured JSON logging and registers the drain.
func BootObservability(cfg config.Config, flick string, lifecycle *Lifecycle) (observability.Telemetry, error) {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))
	obs, err := otel.Boot(cfg, flick)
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
