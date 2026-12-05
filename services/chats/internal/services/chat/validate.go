package chat

import (
	"fmt"
	"strings"
	"unicode/utf8"

	chatmodels "github.com/kunalPisolkar24/detectAI/services/chats/internal/models/chat"
	"github.com/kunalPisolkar24/detectAI/services/chats/internal/services"
)

func ValidateChatTitle(title string) error {
	if err := nonEmpty("title", title); err != nil {
		return err
	}
	return bounded("title", title, chatmodels.MaxTitleLen)
}

func ValidateChatID(chatID string) error {
	return nonEmpty("chat_id", chatID)
}

func ValidateContent(content string) error {
	if err := nonEmpty("content", content); err != nil {
		return err
	}
	return bounded("content", content, chatmodels.MaxContentLen)
}

func ValidateUserMessage(msg chatmodels.Message) error {
	if err := ValidateChatID(msg.ChatID); err != nil {
		return err
	}
	if msg.Role != chatmodels.RoleUser {
		return &services.ValidationError{Field: "role", Reason: fmt.Sprintf("must be %q on a user message; got %q", chatmodels.RoleUser, msg.Role)}
	}
	if msg.Analysis != nil {
		return &services.ValidationError{Field: "analysis", Reason: "must be unset on a user message"}
	}
	return ValidateContent(msg.Content)
}

func ValidateAnalysisMessage(msg chatmodels.Message) error {
	if err := ValidateChatID(msg.ChatID); err != nil {
		return err
	}
	if msg.Role != chatmodels.RoleAssistant {
		return &services.ValidationError{Field: "role", Reason: fmt.Sprintf("must be %q on an analysis message; got %q", chatmodels.RoleAssistant, msg.Role)}
	}
	if msg.Content != "" {
		return &services.ValidationError{Field: "content", Reason: "must be empty on an analysis message"}
	}
	if msg.Analysis == nil {
		return &services.ValidationError{Field: "analysis", Reason: "is required on an analysis message"}
	}
	if err := nonEmpty("source_message_id", msg.Analysis.SourceMessageID); err != nil {
		return err
	}
	if !validState(msg.Analysis.State) {
		return &services.ValidationError{Field: "state", Reason: fmt.Sprintf("must be running, completed, failed, or cancelled; got %q", msg.Analysis.State)}
	}
	if msg.Analysis.Model != chatmodels.ModelSpark && msg.Analysis.Model != chatmodels.ModelFlare {
		return &services.ValidationError{Field: "model", Reason: fmt.Sprintf("must be spark or flare; got %q", msg.Analysis.Model)}
	}
	if msg.Analysis.State == chatmodels.StateCompleted && msg.Analysis.Result == nil {
		return &services.ValidationError{Field: "result", Reason: "is required when the state is completed"}
	}
	if msg.Analysis.State == chatmodels.StateFailed && msg.Analysis.Error == "" {
		return &services.ValidationError{Field: "error", Reason: "is required when the state is failed"}
	}
	return nil
}

func DeriveChatTitle(initialMessage string) string {
	title := strings.TrimSpace(initialMessage)
	if utf8.RuneCountInString(title) > chatmodels.MaxTitleLen {
		title = string([]rune(title)[:chatmodels.MaxTitleLen])
	}
	return title
}

func validState(state chatmodels.AnalysisState) bool {
	switch state {
	case chatmodels.StateRunning, chatmodels.StateCompleted, chatmodels.StateFailed, chatmodels.StateCancelled:
		return true
	}
	return false
}

func nonEmpty(field, value string) error {
	if strings.TrimSpace(value) == "" {
		return &services.ValidationError{Field: field, Reason: "must not be empty"}
	}
	return nil
}

func bounded(field, value string, maximum int) error {
	if utf8.RuneCountInString(value) > maximum {
		return &services.ValidationError{Field: field, Reason: fmt.Sprintf("must be at most %d characters", maximum)}
	}
	return nil
}
