package repository

import (
	"context"
	"fmt"
	"net/netip"
	"time"

	"github.com/google/uuid"

	"github.com/kunalPisolkar24/detectAI/services/users/internal/db/sqlc"
	"github.com/kunalPisolkar24/detectAI/services/users/internal/models"
)

type SessionRepository interface {
	RegisterUser(ctx context.Context, user models.User, session models.Session, identityID uuid.UUID) error
	RegisterOAuthUser(ctx context.Context, user models.User, session models.Session, identityID uuid.UUID, emailVerifiedAt time.Time, provider models.Provider, providerAccountID string) error
	CreateSession(ctx context.Context, session models.Session) error
	GetSessionByID(ctx context.Context, id uuid.UUID) (models.SessionLookup, error)
	RotateSession(ctx context.Context, id uuid.UUID, newHash []byte, expectedVersion int, newExpiresAt time.Time) error
	TouchSession(ctx context.Context, id uuid.UUID, seenAt time.Time) (bool, error)
	ListSessionsForUser(ctx context.Context, userID uuid.UUID) ([]models.SessionSummary, error)
	RevokeSession(ctx context.Context, id, userID uuid.UUID) error
	RevokeAllSessionsForUser(ctx context.Context, userID uuid.UUID) error
	CleanupExpiredSessions(ctx context.Context, limit int) (int, error)
}

func (r *Postgres) RegisterUser(ctx context.Context, user models.User, session models.Session, identityID uuid.UUID) error {
	err := r.queries.RegisterUser(ctx, sqlc.RegisterUserParams{
		ID:             user.ID,
		IdentityID:     identityID,
		Email:          user.Email,
		PasswordHash:   text(user.PasswordHash),
		FirstName:      text(user.FirstName),
		LastName:       text(user.LastName),
		Name:           text(user.Name),
		Image:          text(user.Image),
		SessionID:      session.ID,
		TokenHash:      session.TokenHash,
		ExpiresAt:      timestamp(session.ExpiresAt),
		IpAddress:      inetValue(session.IPAddress),
		UserAgent:      session.UserAgent,
		Browser:        session.Browser,
		BrowserVersion: session.BrowserVersion,
		Os:             session.OS,
		DeviceType:     session.DeviceType,
		CountryCode:    session.CountryCode,
		City:           session.City,
	})
	return wrap("register user", err, nil, models.ErrEmailTaken)
}

func (r *Postgres) RegisterOAuthUser(ctx context.Context, user models.User, session models.Session, identityID uuid.UUID, emailVerifiedAt time.Time, provider models.Provider, providerAccountID string) error {
	err := r.queries.RegisterOAuthUser(ctx, sqlc.RegisterOAuthUserParams{
		ID:                user.ID,
		IdentityID:        identityID,
		Email:             user.Email,
		EmailVerifiedAt:   timestamp(emailVerifiedAt),
		FirstName:         text(user.FirstName),
		LastName:          text(user.LastName),
		Name:              text(user.Name),
		Image:             text(user.Image),
		Provider:          string(provider),
		ProviderAccountID: providerAccountID,
		SessionID:         session.ID,
		TokenHash:         session.TokenHash,
		ExpiresAt:         timestamp(session.ExpiresAt),
		IpAddress:         inetValue(session.IPAddress),
		UserAgent:         session.UserAgent,
		Browser:           session.Browser,
		BrowserVersion:    session.BrowserVersion,
		Os:                session.OS,
		DeviceType:        session.DeviceType,
		CountryCode:       session.CountryCode,
		City:              session.City,
	})
	return wrap("register oauth user", err, nil, models.ErrConflict)
}

func (r *Postgres) CreateSession(ctx context.Context, session models.Session) error {
	err := r.queries.CreateSession(ctx, sqlc.CreateSessionParams{
		ID:             session.ID,
		UserID:         session.UserID,
		TokenHash:      session.TokenHash,
		ExpiresAt:      timestamp(session.ExpiresAt),
		IpAddress:      inetValue(session.IPAddress),
		UserAgent:      session.UserAgent,
		Browser:        session.Browser,
		BrowserVersion: session.BrowserVersion,
		Os:             session.OS,
		DeviceType:     session.DeviceType,
		CountryCode:    session.CountryCode,
		City:           session.City,
	})
	return wrap("create session", err, nil, nil)
}

func (r *Postgres) GetSessionByID(ctx context.Context, id uuid.UUID) (models.SessionLookup, error) {
	row, err := r.queries.GetSessionByID(ctx, id)
	if err != nil {
		return models.SessionLookup{}, wrap("get session by id", err, models.ErrInvalidToken, nil)
	}
	return models.SessionLookup{
		Session: models.Session{
			ID:             row.ID,
			UserID:         row.UserID,
			TokenHash:      row.TokenHash,
			ExpiresAt:      row.ExpiresAt.Time,
			RevokedAt:      nullTime(row.RevokedAt),
			IPAddress:      address(row.IpAddress),
			UserAgent:      row.UserAgent,
			Browser:        row.Browser,
			BrowserVersion: row.BrowserVersion,
			OS:             row.Os,
			DeviceType:     row.DeviceType,
			CountryCode:    row.CountryCode,
			City:           row.City,
			LastSeenAt:     row.LastSeenAt.Time,
			CreatedAt:      row.CreatedAt.Time,
			UpdatedAt:      row.UpdatedAt.Time,
		},
		TokenVersion: int(row.TokenVersion),
	}, nil
}

func (r *Postgres) RotateSession(ctx context.Context, id uuid.UUID, newHash []byte, expectedVersion int, newExpiresAt time.Time) error {
	rotated, err := r.queries.RotateSession(ctx, sqlc.RotateSessionParams{
		ID:              id,
		NewHash:         newHash,
		ExpectedVersion: int32(expectedVersion),
		NewExpiresAt:    timestamp(newExpiresAt),
	})
	if err != nil {
		return wrap("rotate session", err, models.ErrInvalidToken, nil)
	}
	if !rotated {
		return fmt.Errorf("repository: rotate session: %w", models.ErrInvalidToken)
	}
	return nil
}

func (r *Postgres) TouchSession(ctx context.Context, id uuid.UUID, seenAt time.Time) (bool, error) {
	touched, err := r.queries.TouchSession(ctx, sqlc.TouchSessionParams{
		ID:     id,
		SeenAt: timestamp(seenAt),
	})
	if err != nil {
		return false, wrap("touch session", err, nil, nil)
	}
	return touched, nil
}

func (r *Postgres) ListSessionsForUser(ctx context.Context, userID uuid.UUID) ([]models.SessionSummary, error) {
	rows, err := r.queries.ListSessionsForUser(ctx, userID)
	if err != nil {
		return nil, wrap("list sessions for user", err, nil, nil)
	}
	sessions := make([]models.SessionSummary, 0, len(rows))
	for _, row := range rows {
		sessions = append(sessions, models.SessionSummary{
			ID:             row.ID,
			CreatedAt:      row.CreatedAt.Time,
			LastSeenAt:     row.LastSeenAt.Time,
			ExpiresAt:      row.ExpiresAt.Time,
			IPAddress:      address(row.IpAddress),
			Browser:        row.Browser,
			BrowserVersion: row.BrowserVersion,
			OS:             row.Os,
			DeviceType:     row.DeviceType,
			CountryCode:    row.CountryCode,
			City:           row.City,
		})
	}
	return sessions, nil
}

func (r *Postgres) RevokeSession(ctx context.Context, id, userID uuid.UUID) error {
	return wrap("revoke session", r.queries.RevokeSession(ctx, sqlc.RevokeSessionParams{
		ID:     id,
		UserID: userID,
	}), nil, nil)
}

func (r *Postgres) RevokeAllSessionsForUser(ctx context.Context, userID uuid.UUID) error {
	return wrap("revoke all sessions for user", r.queries.RevokeAllSessionsForUser(ctx, userID), nil, nil)
}

func (r *Postgres) CleanupExpiredSessions(ctx context.Context, limit int) (int, error) {
	deleted, err := r.queries.CleanupExpiredSessions(ctx, int32(limit))
	if err != nil {
		return 0, wrap("cleanup expired sessions", err, nil, nil)
	}
	return int(deleted), nil
}

func inetValue(ip netip.Addr) netip.Addr {
	if !ip.IsValid() {
		return netip.IPv4Unspecified()
	}
	return ip.Unmap()
}

func address(ip netip.Addr) netip.Addr {
	if !ip.IsValid() || ip.IsUnspecified() {
		return netip.Addr{}
	}
	return ip.Unmap()
}
