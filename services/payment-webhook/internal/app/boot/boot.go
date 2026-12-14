// Package boot assembles and runs the payment webhook service.
package boot

import (
	"context"
	"fmt"
	"log"

	"github.com/kunalPisolkar24/detectAI/services/payment-webhook/internal/app/server"
	"github.com/kunalPisolkar24/detectAI/services/payment-webhook/internal/config"
	"github.com/kunalPisolkar24/detectAI/services/payment-webhook/internal/platform/observability"
	"github.com/kunalPisolkar24/detectAI/services/payment-webhook/internal/router"
)

func Run() error {
	flick, err := config.DeploymentFlick()
	if err != nil {
		return fmt.Errorf("boot: deployment flick: %w", err)
	}
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("boot: load config: %w", err)
	}

	publisher, err := NewPublisher(cfg)
	if err != nil {
		return err
	}
	obs, err := BootObservability(cfg, flick)
	if err != nil {
		return err
	}
	defer ShutdownObservability(obs)

	srv := NewHTTPServer(cfg, router.New(router.Dependencies{
		Config:    cfg,
		Publisher: publisher,
		Telemetry: obs,
	}))
	if err := server.Run(srv, cfg.DrainTimeout); err != nil {
		return fmt.Errorf("server exited: %w", err)
	}
	return nil
}

func ShutdownObservability(obs observability.Telemetry) {
	ctx, cancel := context.WithTimeout(context.Background(), telemetryBudget)
	defer cancel()
	if err := obs.Shutdown(ctx); err != nil {
		log.Printf("observability drain incomplete: %v", err)
	}
}
