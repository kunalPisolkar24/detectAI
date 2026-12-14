package chat

import (
	"log/slog"

	"github.com/kunalPisolkar24/detectAI/services/chats/internal/platform/cache/coalescer"
	"github.com/kunalPisolkar24/detectAI/services/chats/internal/platform/cache/entries"
	"github.com/kunalPisolkar24/detectAI/services/chats/internal/platform/cache/lock"
	"github.com/kunalPisolkar24/detectAI/services/chats/internal/platform/observability"
	chatrepo "github.com/kunalPisolkar24/detectAI/services/chats/internal/repository/chat"
)

type Dependencies struct {
	Repo      chatrepo.Repository
	Cache     entries.Cache
	Locker    lock.Locker
	Flights   coalescer.Coalescer
	Policy    lock.Policy
	Logger    *slog.Logger
	Telemetry observability.Telemetry
}
