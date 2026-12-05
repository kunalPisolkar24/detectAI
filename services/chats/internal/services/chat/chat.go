package chat

import (
	"context"
	"errors"
	"github.com/kunalPisolkar24/detectAI/services/chats/internal/services"
	"time"

	chatmodels "github.com/kunalPisolkar24/detectAI/services/chats/internal/models/chat"
)

func (s *ChatService) CreateChat(ctx context.Context, ownerID, initialMessage string) (chatmodels.Chat, error) {
	if err := ValidateContent(initialMessage); err != nil {
		return chatmodels.Chat{}, s.reject(err)
	}
	title := DeriveChatTitle(initialMessage)
	if err := ValidateChatTitle(title); err != nil {
		return chatmodels.Chat{}, s.reject(err)
	}

	chat, err := s.repo.CreateChat(ctx, ownerID, title)
	if err != nil {
		return chatmodels.Chat{}, err
	}
	if _, err := s.repo.SaveUserMessage(ctx, ownerID, chatmodels.Message{
		ChatID:  chat.ID,
		Role:    chatmodels.RoleUser,
		Content: initialMessage,
	}); err != nil {
		return chatmodels.Chat{}, err
	}
	s.clearMissing(ctx, ownerID, chat.ID)
	s.invalidateOwner(ctx, ownerID)
	return chat, nil
}

func (s *ChatService) GetChat(ctx context.Context, ownerID, chatID string) (chatmodels.Chat, []chatmodels.Message, string, error) {
	if err := ValidateChatID(chatID); err != nil {
		return chatmodels.Chat{}, nil, "", s.reject(err)
	}
	chat, err := s.cachedChat(ctx, ownerID, chatID)
	if err != nil {
		return chatmodels.Chat{}, nil, "", err
	}
	page, err := s.headPage(ctx, ownerID, chatID, chatmodels.DefaultHistoryLimit)
	if err != nil {
		return chatmodels.Chat{}, nil, "", err
	}
	return chat, page.Messages, page.NextCursor, nil
}

func (s *ChatService) ListChats(ctx context.Context, ownerID string, limit int) ([]chatmodels.ChatSummary, error) {
	return s.cachedList(ctx, ownerID, chatmodels.ClampChatsLimit(limit))
}

func (s *ChatService) RenameChat(ctx context.Context, ownerID, chatID, title string) (chatmodels.ChatSummary, error) {
	if err := ValidateChatID(chatID); err != nil {
		return chatmodels.ChatSummary{}, s.reject(err)
	}
	if err := ValidateChatTitle(title); err != nil {
		return chatmodels.ChatSummary{}, s.reject(err)
	}
	summary, err := s.repo.RenameChat(ctx, ownerID, chatID, title)
	if err != nil {
		return chatmodels.ChatSummary{}, err
	}
	s.invalidateMeta(ctx, chatID, ownerID)
	return summary, nil
}

func (s *ChatService) DeleteChat(ctx context.Context, ownerID, chatID string) error {
	if err := ValidateChatID(chatID); err != nil {
		return s.reject(err)
	}
	if err := s.repo.DeleteChat(ctx, ownerID, chatID); err != nil {
		return err
	}
	s.invalidateChat(ctx, chatID, ownerID)
	return nil
}

func (s *ChatService) SaveUserMessage(ctx context.Context, ownerID, chatID, messageID, content string, createdAt time.Time) (chatmodels.Message, error) {
	message := chatmodels.Message{
		ID:        messageID,
		ChatID:    chatID,
		Role:      chatmodels.RoleUser,
		Content:   content,
		CreatedAt: createdAt,
	}
	if err := ValidateUserMessage(message); err != nil {
		return chatmodels.Message{}, s.reject(err)
	}
	saved, err := s.repo.SaveUserMessage(ctx, ownerID, message)
	if err != nil {
		return chatmodels.Message{}, err
	}
	s.invalidateChat(ctx, chatID, ownerID)
	return saved, nil
}

func (s *ChatService) SaveAnalysisMessage(ctx context.Context, ownerID, chatID, messageID string, createdAt time.Time, analysis *chatmodels.Analysis) (chatmodels.Message, error) {
	message := chatmodels.Message{
		ID:        messageID,
		ChatID:    chatID,
		Role:      chatmodels.RoleAssistant,
		CreatedAt: createdAt,
		Analysis:  analysis,
	}
	if err := ValidateAnalysisMessage(message); err != nil {
		return chatmodels.Message{}, s.reject(err)
	}
	saved, err := s.repo.SaveAnalysisMessage(ctx, ownerID, message)
	if err != nil {
		return chatmodels.Message{}, err
	}
	s.invalidateChat(ctx, chatID, ownerID)
	return saved, nil
}

func (s *ChatService) GetChatHistory(ctx context.Context, ownerID, chatID, cursor string, limit int) ([]chatmodels.Message, string, error) {
	if err := ValidateChatID(chatID); err != nil {
		return nil, "", s.reject(err)
	}
	limit = chatmodels.ClampHistoryLimit(limit)
	if cursor != "" {
		messages, next, err := s.repo.ChatHistory(ctx, ownerID, chatID, cursor, limit)
		if err != nil {
			return nil, "", err
		}
		return messages, next, nil
	}
	if _, err := s.cachedChat(ctx, ownerID, chatID); err != nil {
		return nil, "", err
	}
	page, err := s.headPage(ctx, ownerID, chatID, limit)
	if err != nil {
		return nil, "", err
	}
	return page.Messages, page.NextCursor, nil
}

func (s *ChatService) reject(err error) error {
	var validation *services.ValidationError
	if errors.As(err, &validation) {
		s.telemetry.RecordValidationRejection(validation.Field)
	}
	return err
}
