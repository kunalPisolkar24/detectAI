package chat

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"go.mongodb.org/mongo-driver/v2/bson"
)

func (s AnalysisState) Valid() bool {
	switch s {
	case StateRunning, StateCompleted, StateFailed, StateCancelled:
		return true
	}
	return false
}

func (a *Analysis) IsTerminal() bool {
	if a == nil {
		return false
	}
	switch a.State {
	case StateCompleted, StateFailed, StateCancelled:
		return true
	}
	return false
}

func (a *Analysis) SameAs(other *Analysis) bool {
	if a == nil || other == nil {
		return a == other
	}
	if a.State != other.State ||
		a.Model != other.Model ||
		a.SourceMessageID != other.SourceMessageID ||
		a.Error != other.Error {
		return false
	}
	return a.Result.SameAs(other.Result)
}

func (r *AnalysisResult) SameAs(other *AnalysisResult) bool {
	if r == nil || other == nil {
		return r == other
	}
	if r.Label != other.Label ||
		r.Confidence != other.Confidence ||
		r.Scores != other.Scores {
		return false
	}
	if !slices.Equal(r.Highlights, other.Highlights) {
		return false
	}
	return reflect.DeepEqual(normalizeRaw(r.Raw), normalizeRaw(other.Raw))
}

// normalizeRaw flattens the document types bson decodes into, so a stored
// payload and the one that produced it compare equal.
func normalizeRaw(value any) any {
	switch typed := value.(type) {
	case bson.D:
		out := make(map[string]any, len(typed))
		for _, element := range typed {
			out[element.Key] = normalizeRaw(element.Value)
		}
		return out
	case bson.A:
		out := make([]any, len(typed))
		for i, element := range typed {
			out[i] = normalizeRaw(element)
		}
		return out
	case map[string]any:
		out := make(map[string]any, len(typed))
		for key, element := range typed {
			out[key] = normalizeRaw(element)
		}
		return out
	case []any:
		out := make([]any, len(typed))
		for i, element := range typed {
			out[i] = normalizeRaw(element)
		}
		return out
	default:
		return value
	}
}

func ClampHistoryLimit(limit int) int {
	return clamp(limit, DefaultHistoryLimit, MaxHistoryLimit)
}

func ClampChatsLimit(limit int) int {
	return clamp(limit, DefaultChatsLimit, MaxChatsLimit)
}

func clamp(limit, fallback, maximum int) int {
	if limit <= 0 {
		return fallback
	}
	if limit > maximum {
		return maximum
	}
	return limit
}

func DeriveChatTitle(initialMessage string) string {
	title := strings.TrimSpace(initialMessage)
	if utf8.RuneCountInString(title) > MaxTitleLen {
		title = string([]rune(title)[:MaxTitleLen])
	}
	return title
}

func EncodeCursor(chatID string, createdAt time.Time, id string) (string, error) {
	payload, err := json.Marshal(CursorKey{ChatID: chatID, T: createdAt, ID: id})
	if err != nil {
		return "", fmt.Errorf("models: encode cursor: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(payload), nil
}

func DecodeCursor(cursor string) (CursorKey, error) {
	payload, err := base64.RawURLEncoding.Strict().DecodeString(cursor)
	if err != nil {
		return CursorKey{}, fmt.Errorf("models: decode cursor: %w", err)
	}
	var key CursorKey
	if err := json.Unmarshal(payload, &key); err != nil {
		return CursorKey{}, fmt.Errorf("models: decode cursor: %w", err)
	}
	if key.ChatID == "" || key.ID == "" || key.T.IsZero() {
		return CursorKey{}, errIncompleteCursor
	}
	return key, nil
}
