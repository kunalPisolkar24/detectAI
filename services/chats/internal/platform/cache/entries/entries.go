package entries

import (
	"context"

	chatmodels "github.com/kunalPisolkar24/detectAI/services/chats/internal/models/chat"
	"github.com/kunalPisolkar24/detectAI/services/chats/internal/platform/cache/keys"
	"github.com/kunalPisolkar24/detectAI/services/chats/internal/platform/cache/store"
)

// Cache is the cache-aside surface over a chat's meta, the head page of its
// messages, and an owner's sidebar list. A miss is (zero value, false, nil);
// an error means the cache plane itself failed and the caller absorbs it,
// because a cache fault never fails an RPC.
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

const missingMarker = "1"

type Entries struct {
	store store.Store
}

var _ Cache = (*Entries)(nil)

func New(store store.Store) *Entries {
	return &Entries{store: store}
}

func (e *Entries) Chat(ctx context.Context, chatID string) (chatmodels.Chat, bool, error) {
	var chat chatmodels.Chat
	found, err := e.store.Get(ctx, keys.ChatKey(chatID), &chat)
	if err != nil || !found {
		return chatmodels.Chat{}, false, err
	}
	return chat, true, nil
}

func (e *Entries) PutChat(ctx context.Context, chat chatmodels.Chat) error {
	return e.store.Set(ctx, keys.ChatKey(chat.ID), chat, keys.ChatMetaTTL)
}

func (e *Entries) ChatList(ctx context.Context, ownerID string) ([]chatmodels.ChatSummary, bool, error) {
	var chats []chatmodels.ChatSummary
	found, err := e.store.Get(ctx, keys.OwnerChatsKey(ownerID), &chats)
	if err != nil || !found {
		return nil, false, err
	}
	if chats == nil {
		chats = []chatmodels.ChatSummary{}
	}
	return chats, true, nil
}

func (e *Entries) PutChatList(ctx context.Context, ownerID string, chats []chatmodels.ChatSummary) error {
	return e.store.Set(ctx, keys.OwnerChatsKey(ownerID), chats, keys.ChatListTTL)
}

func (e *Entries) Head(ctx context.Context, chatID string) (chatmodels.Page, bool, error) {
	var page chatmodels.Page
	found, err := e.store.Get(ctx, keys.ChatHeadKey(chatID), &page)
	if err != nil || !found {
		return chatmodels.Page{}, false, err
	}
	if page.Messages == nil {
		page.Messages = []chatmodels.Message{}
	}
	return page, true, nil
}

func (e *Entries) PutHead(ctx context.Context, chatID string, page chatmodels.Page) error {
	return e.store.Set(ctx, keys.ChatHeadKey(chatID), page, keys.ChatHeadTTL)
}

func (e *Entries) InvalidateMeta(ctx context.Context, chatID string) error {
	return e.store.Delete(ctx, keys.ChatKey(chatID))
}

func (e *Entries) InvalidateChat(ctx context.Context, chatID string) error {
	return e.store.Delete(ctx, keys.ChatKey(chatID), keys.ChatHeadKey(chatID))
}

func (e *Entries) InvalidateOwner(ctx context.Context, ownerID string) error {
	return e.store.Delete(ctx, keys.OwnerChatsKey(ownerID))
}

func (e *Entries) Missing(ctx context.Context, ownerID, chatID string) (bool, error) {
	var marker string
	found, err := e.store.Get(ctx, keys.MissKey(keys.ChatLookupResource(ownerID, chatID)), &marker)
	if err != nil || !found {
		return false, err
	}
	return marker == missingMarker, nil
}

func (e *Entries) MarkMissing(ctx context.Context, ownerID, chatID string) error {
	return e.store.Set(ctx, keys.MissKey(keys.ChatLookupResource(ownerID, chatID)), missingMarker, keys.NegativeTTL)
}

func (e *Entries) ClearMissing(ctx context.Context, ownerID, chatID string) error {
	return e.store.Delete(ctx, keys.MissKey(keys.ChatLookupResource(ownerID, chatID)))
}
