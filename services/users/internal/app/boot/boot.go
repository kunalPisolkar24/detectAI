// Package boot assembles and runs the users service.
package boot

import (
	"context"
	"fmt"
	"time"

	"github.com/kunalPisolkar24/detectAI/services/users/internal/app/server"
	"github.com/kunalPisolkar24/detectAI/services/users/internal/config"
)

const (
	bootBudget           = 10 * time.Second
	connectRetryInterval = 500 * time.Millisecond
	disconnectBudget     = 5 * time.Second
)

func Run() error {
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("boot: load config: %w", err)
	}

	lifecycle := newLifecycle()
	defer lifecycle.drain()

	bootCtx, cancel := context.WithTimeout(context.Background(), bootBudget)
	defer cancel()

	deps, err := newDependencies(bootCtx, cfg, lifecycle)
	if err != nil {
		return err
	}

	srv := newHTTPServer(cfg, newRouter(cfg, deps))
	if err := server.Run(srv, cfg.DrainTimeout); err != nil {
		return fmt.Errorf("server exited: %w", err)
	}
	return nil
}
