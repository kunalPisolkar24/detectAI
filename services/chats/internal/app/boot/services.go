package boot

import (
	"log/slog"
	"net/http"

	"github.com/kunalPisolkar24/detectAI/services/chats/internal/config"
	ratelimit "github.com/kunalPisolkar24/detectAI/services/chats/internal/handlers/interceptors/ratelimit"
	"github.com/kunalPisolkar24/detectAI/services/chats/internal/platform/cache/coalescer"
	"github.com/kunalPisolkar24/detectAI/services/chats/internal/platform/cache/lock"
	"github.com/kunalPisolkar24/detectAI/services/chats/internal/router"
	chatservice "github.com/kunalPisolkar24/detectAI/services/chats/internal/services/chat"
)

func NewRouter(cfg config.Config, deps *Dependencies) http.Handler {
	service := NewChatService(cfg, deps)
	limits := ratelimit.Limits{
		Read:   cfg.RateLimitReadMax,
		Create: cfg.RateLimitCreateMax,
		Write:  cfg.RateLimitWriteMax,
	}
	return router.New(
		deps.DBClient, service, cfg.APIKey, deps.Plane.Limiter, limits, slog.Default(), deps.Obs,
	)
}

func NewChatService(cfg config.Config, deps *Dependencies) *chatservice.ChatService {
	return chatservice.NewChatService(
		deps.Repo, deps.Plane.Entries, deps.Plane.Locker,
		coalescer.NewFlightGroup(), lock.NewPolicy(cfg.LockTTL),
		slog.Default(), deps.Obs,
	)
}
