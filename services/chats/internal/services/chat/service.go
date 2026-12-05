package chat

import (
	"log/slog"

	"github.com/kunalPisolkar24/detectAI/services/chats/internal/platform/cache/lock"
	"github.com/kunalPisolkar24/detectAI/services/chats/internal/platform/observability"
	chatrepo "github.com/kunalPisolkar24/detectAI/services/chats/internal/repository/chat"
	"github.com/kunalPisolkar24/detectAI/services/chats/internal/services"
)

type ChatService struct {
	repo      chatrepo.Repository
	cache     services.Cache
	locker    services.Locker
	flights   services.Coalescer
	policy    lock.Policy
	logger    *slog.Logger
	telemetry observability.Telemetry
}

func NewChatService(
	repo chatrepo.Repository,
	entries services.Cache,
	locker services.Locker,
	flights services.Coalescer,
	policy lock.Policy,
	logger *slog.Logger,
	telemetry observability.Telemetry,
) *ChatService {
	return &ChatService{
		repo: repo, cache: entries, locker: locker, flights: flights,
		policy: policy, logger: logger, telemetry: telemetry,
	}
}

var _ services.Service = (*ChatService)(nil)
