package auth

import (
	"context"
	"log/slog"

	"github.com/google/uuid"

	authmodels "github.com/kunalPisolkar24/detectAI/services/users/internal/models/auth"
	"github.com/kunalPisolkar24/detectAI/services/users/internal/repository"
	"github.com/kunalPisolkar24/detectAI/services/users/internal/services"
)

const maxCleanupBatch = 10000

type UserService struct {
	users    repository.UserRepository
	sessions repository.SessionRepository
	cache    services.UserCacheInvalidator
}

func (s *UserService) GetMe(ctx context.Context, id uuid.UUID) (authmodels.User, error) {
	return s.users.GetUserByID(ctx, id)
}

func (s *UserService) Logout(ctx context.Context, userID, sessionID uuid.UUID) error {
	if err := s.sessions.RevokeSession(ctx, sessionID, userID); err != nil {
		return err
	}
	return s.invalidateCache(ctx, userID)
}

func (s *UserService) ListSessions(ctx context.Context, userID uuid.UUID) ([]authmodels.SessionSummary, error) {
	return s.sessions.ListSessionsForUser(ctx, userID)
}

func (s *UserService) RevokeSession(ctx context.Context, userID, sessionID uuid.UUID) error {
	if err := s.sessions.RevokeSession(ctx, sessionID, userID); err != nil {
		return err
	}
	return s.invalidateCache(ctx, userID)
}

func (s *UserService) LogoutAll(ctx context.Context, userID uuid.UUID) error {
	if err := s.sessions.RevokeAllSessionsForUser(ctx, userID); err != nil {
		return err
	}
	return s.invalidateCache(ctx, userID)
}

func (s *UserService) Cleanup(ctx context.Context, batchLimit int) (int, error) {
	if batchLimit < 1 || batchLimit > maxCleanupBatch {
		return 0, services.ErrInvalidInput
	}
	return s.sessions.CleanupExpiredSessions(ctx, batchLimit)
}

func (s *UserService) invalidateCache(ctx context.Context, userID uuid.UUID) error {
	if err := s.cache.Invalidate(ctx, userID); err != nil {
		slog.Warn("services: logout cache invalidation failed", "user", userID, "error", err)
	}
	return nil
}
