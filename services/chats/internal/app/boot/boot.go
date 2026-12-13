// Package boot assembles and runs the chats service.
package boot

import (
	"context"
	"fmt"
	"time"

	"github.com/kunalPisolkar24/detectAI/services/chats/internal/app/server"
	"github.com/kunalPisolkar24/detectAI/services/chats/internal/config"
)

const (
	bootBudget           = 10 * time.Second
	connectRetryInterval = 500 * time.Millisecond
	disconnectBudget     = 5 * time.Second
	redisBootBudget      = 5 * time.Second
	telemetryBudget      = 15 * time.Second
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

	lifecycle := NewLifecycle()
	defer lifecycle.Drain()

	bootCtx, cancel := context.WithTimeout(context.Background(), bootBudget)
	defer cancel()

	deps, err := NewDependencies(bootCtx, cfg, flick, lifecycle)
	if err != nil {
		return err
	}

	srv := NewHTTPServer(cfg, NewRouter(cfg, deps))
	if err := server.Run(srv, cfg.DrainTimeout); err != nil {
		return fmt.Errorf("server exited: %w", err)
	}
	return nil
}
