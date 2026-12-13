// Package boot assembles and runs the users service.
package boot

import (
	"context"
	"fmt"
	"time"

	"github.com/kunalPisolkar24/detectAI/services/users/internal/app/server"
	"github.com/kunalPisolkar24/detectAI/services/users/internal/config"
	otelobs "github.com/kunalPisolkar24/detectAI/services/users/internal/platform/observability/otel"
)

const (
	bootBudget           = 10 * time.Second
	connectRetryInterval = 500 * time.Millisecond
	disconnectBudget     = 5 * time.Second
	redisBootBudget      = 5 * time.Second
)

func Run() error {
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("boot: load config: %w", err)
	}

	lifecycle := newLifecycle()
	defer lifecycle.drain()

	telemetry, err := otelobs.Boot(otelobs.Config{
		Endpoint:       cfg.OTelEndpoint,
		LicenseKey:     cfg.NewRelicKey,
		ServiceName:    cfg.OTelName,
		ServiceVersion: cfg.OTelVersion,
		SampleRatio:    cfg.OTelSampleRatio,
	})
	if err != nil {
		return fmt.Errorf("boot: observability: %w", err)
	}
	lifecycle.add("observability", telemetry.Shutdown)

	bootCtx, cancel := context.WithTimeout(context.Background(), bootBudget)
	defer cancel()

	deps, err := newDependencies(bootCtx, cfg, lifecycle, telemetry)
	if err != nil {
		return err
	}

	srv := newHTTPServer(cfg, newRouter(cfg, deps))
	if err := server.Run(srv, cfg.DrainTimeout); err != nil {
		return fmt.Errorf("server exited: %w", err)
	}
	return nil
}
