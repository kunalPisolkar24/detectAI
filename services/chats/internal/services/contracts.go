// Package services holds the contracts shared by the chat use cases and their callers.
package services

import (
	"context"
	"fmt"
	"time"

	chatmodels "github.com/kunalPisolkar24/detectAI/services/chats/internal/models/chat"
)

type Service interface {
	CreateChat(ctx context.Context, ownerID, initialMessage string) (chatmodels.Chat, error)
	GetChat(ctx context.Context, ownerID, chatID string) (chatmodels.Chat, []chatmodels.Message, string, error)
	ListChats(ctx context.Context, ownerID string, limit int) ([]chatmodels.ChatSummary, error)
	RenameChat(ctx context.Context, ownerID, chatID, title string) (chatmodels.ChatSummary, error)
	DeleteChat(ctx context.Context, ownerID, chatID string) error
	SaveUserMessage(ctx context.Context, ownerID, chatID, messageID, content string, createdAt time.Time) (chatmodels.Message, error)
	SaveAnalysisMessage(ctx context.Context, ownerID, chatID, messageID string, createdAt time.Time, analysis *chatmodels.Analysis) (chatmodels.Message, error)
	GetChatHistory(ctx context.Context, ownerID, chatID, cursor string, limit int) ([]chatmodels.Message, string, error)
}

// Cache is the consumer-owned view of the cache plane. The concrete entries
// satisfy it structurally, so a coalescing or locking decorator can replace
// them without changing this package or its callers.
type Cache interface {
	Chat(ctx context.Context, chatID string) (chatmodels.Chat, bool, error)
	PutChat(ctx context.Context, chat chatmodels.Chat) error
	ChatList(ctx context.Context, ownerID string) ([]chatmodels.ChatSummary, bool, error)
	PutChatList(ctx context.Context, ownerID string, chats []chatmodels.ChatSummary) error
	Head(ctx context.Context, chatID string) (chatmodels.Page, bool, error)
	PutHead(ctx context.Context, chatID string, page chatmodels.Page) error
	InvalidateMeta(ctx context.Context, chatID string) error
	InvalidateChat(ctx context.Context, chatID string) error
	InvalidateOwner(ctx context.Context, ownerID string) error
	Missing(ctx context.Context, ownerID, chatID string) (bool, error)
	MarkMissing(ctx context.Context, ownerID, chatID string) error
	ClearMissing(ctx context.Context, ownerID, chatID string) error
}

type Locker interface {
	Acquire(ctx context.Context, key string, ttl time.Duration) (string, error)
	Release(ctx context.Context, key, token string) error
}

type Coalescer interface {
	Do(ctx context.Context, key string, fn func(context.Context) (any, error)) (any, error)
}

type ValidationError struct {
	Field  string
	Reason string
}

func (e *ValidationError) Error() string {
	return fmt.Sprintf("services: %s %s", e.Field, e.Reason)
}
