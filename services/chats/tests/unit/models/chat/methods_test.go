package models_test

import (
	"encoding/base64"
	"testing"
	"time"

	chatmodels "github.com/kunalPisolkar24/detectAI/services/chats/internal/models/chat"
)

func TestEncodeCursorRoundTrips(t *testing.T) {
	createdAt := time.Date(2026, 1, 2, 3, 4, 5, 6000000, time.UTC)

	cursor, err := chatmodels.EncodeCursor("chat-1", createdAt, "m1")
	if err != nil {
		t.Fatalf("EncodeCursor: %v", err)
	}

	key, err := chatmodels.DecodeCursor(cursor)
	if err != nil {
		t.Fatalf("DecodeCursor: %v", err)
	}
	if key.ChatID != "chat-1" {
		t.Errorf("chat id = %q, want %q", key.ChatID, "chat-1")
	}
	if key.ID != "m1" {
		t.Errorf("message id = %q, want %q", key.ID, "m1")
	}
	if !key.T.Equal(createdAt) {
		t.Errorf("timestamp = %v, want %v", key.T, createdAt)
	}
}

func TestDecodeCursorRejectsAMalformedCursor(t *testing.T) {
	for name, cursor := range map[string]string{
		"not base64":      "not base64!!",
		"not json":        "bm90IGpzb24",
		"an empty cursor": "",
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := chatmodels.DecodeCursor(cursor); err == nil {
				t.Fatalf("DecodeCursor(%q) = nil error, want a failure", cursor)
			}
		})
	}
}

func TestDecodeCursorRejectsAnIncompleteKey(t *testing.T) {
	// A payload that decodes but carries no keyset tuple is not a usable boundary.
	payload := base64.RawURLEncoding.EncodeToString([]byte(`{"chat_id":"chat-1"}`))

	if _, err := chatmodels.DecodeCursor(payload); err == nil {
		t.Fatal("DecodeCursor = nil error, want a failure")
	}
}

func TestClampHistoryLimit(t *testing.T) {
	for name, tc := range map[string]struct {
		limit int
		want  int
	}{
		"unset takes the default":    {limit: 0, want: chatmodels.DefaultHistoryLimit},
		"negative takes the default": {limit: -5, want: chatmodels.DefaultHistoryLimit},
		"inside the cap rides":       {limit: 10, want: 10},
		"the cap holds exactly":      {limit: chatmodels.MaxHistoryLimit, want: chatmodels.MaxHistoryLimit},
		"over the cap clamps":        {limit: chatmodels.MaxHistoryLimit + 1, want: chatmodels.MaxHistoryLimit},
	} {
		t.Run(name, func(t *testing.T) {
			if got := chatmodels.ClampHistoryLimit(tc.limit); got != tc.want {
				t.Errorf("ClampHistoryLimit(%d) = %d, want %d", tc.limit, got, tc.want)
			}
		})
	}
}

func TestClampChatsLimit(t *testing.T) {
	for name, tc := range map[string]struct {
		limit int
		want  int
	}{
		"unset takes the default":    {limit: 0, want: chatmodels.DefaultChatsLimit},
		"negative takes the default": {limit: -5, want: chatmodels.DefaultChatsLimit},
		"inside the cap rides":       {limit: 10, want: 10},
		"the cap holds exactly":      {limit: chatmodels.MaxChatsLimit, want: chatmodels.MaxChatsLimit},
		"over the cap clamps":        {limit: chatmodels.MaxChatsLimit + 1, want: chatmodels.MaxChatsLimit},
	} {
		t.Run(name, func(t *testing.T) {
			if got := chatmodels.ClampChatsLimit(tc.limit); got != tc.want {
				t.Errorf("ClampChatsLimit(%d) = %d, want %d", tc.limit, got, tc.want)
			}
		})
	}
}
