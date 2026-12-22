// Package boot assembles and runs the payment webhook service.
package boot

import (
	"context"
	"fmt"

	"go.uber.org/zap"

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
	early := observability.NewLogger("info", "", "", flick, nil, nil)
	zap.ReplaceGlobals(early)
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("boot: load config: %w", err)
	}

	publisher, err := NewPublisher(cfg)
	if err != nil {
		return err
	}
	obs, logger, err := BootObservability(cfg, flick)
	if err != nil {
		return err
	}
	defer ShutdownObservability(obs, early)

	srv := NewHTTPServer(cfg, router.New(router.Dependencies{
		Config:    cfg,
		Publisher: publisher,
		Telemetry: obs,
		Logger:    logger,
	}))
	if err := server.Run(srv, cfg.DrainTimeout, early); err != nil {
		return fmt.Errorf("server exited: %w", err)
	}
	return nil
}

func ShutdownObservability(obs observability.Telemetry, logger *zap.Logger) {
	if logger == nil {
		logger = zap.NewNop()
	}
	ctx, cancel := context.WithTimeout(context.Background(), telemetryBudget)
	defer cancel()
	if err := obs.Shutdown(ctx); err != nil {
		logger.Error("observability drain incomplete", zap.Error(err))
	}
}
