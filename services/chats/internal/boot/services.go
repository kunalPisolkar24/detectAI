package boot

import (
	"log/slog"
	"net/http"

	"github.com/kunalPisolkar24/detectAI/services/chats/internal/cache/coalescer"
	"github.com/kunalPisolkar24/detectAI/services/chats/internal/cache/lock"
	"github.com/kunalPisolkar24/detectAI/services/chats/internal/config"
	"github.com/kunalPisolkar24/detectAI/services/chats/internal/handlers"
	"github.com/kunalPisolkar24/detectAI/services/chats/internal/router"
	"github.com/kunalPisolkar24/detectAI/services/chats/internal/services"
)

func NewRouter(cfg config.Config, deps *Dependencies) http.Handler {
	service := NewChatService(cfg, deps)
	limits := handlers.Limits{
		Read:   cfg.RateLimitReadMax,
		Create: cfg.RateLimitCreateMax,
		Write:  cfg.RateLimitWriteMax,
	}
	return router.New(
		deps.DBClient, service, cfg.APIKey, deps.Plane.Limiter, limits, slog.Default(), deps.Obs,
	)
}

func NewChatService(cfg config.Config, deps *Dependencies) *services.ChatService {
	return services.NewChatService(
		deps.Repo, deps.Plane.Entries, deps.Plane.Locker,
		coalescer.NewFlightGroup(), lock.NewPolicy(cfg.LockTTL),
		slog.Default(), deps.Obs,
	)
}
