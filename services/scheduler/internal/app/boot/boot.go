package boot

import (
	"context"
	"fmt"
	"time"

	"github.com/kunalPisolkar24/detectAI/services/scheduler/internal/app/server"
	"github.com/kunalPisolkar24/detectAI/services/scheduler/internal/config"
	"github.com/kunalPisolkar24/detectAI/services/scheduler/internal/router"
)

const bootBudget = 10 * time.Second

// Run boots the persistent dev scheduler and its probe surface.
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

	core, err := newCore(bootCtx, cfg, flick, lifecycle)
	if err != nil {
		return err
	}

	scheduler, err := NewScheduler(cfg, core.Runner)
	if err != nil {
		return fmt.Errorf("boot: scheduler: %w", err)
	}
	defer scheduler.Stop()

	srv := NewHTTPServer(cfg, router.New(core.Obs))
	if err := server.Run(srv, cfg.DrainTimeout); err != nil {
		return fmt.Errorf("server exited: %w", err)
	}
	return nil
}
