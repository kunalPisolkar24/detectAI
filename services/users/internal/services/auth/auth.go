package auth

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/kunalPisolkar24/detectAI/services/users/internal/models"
	authmodels "github.com/kunalPisolkar24/detectAI/services/users/internal/models/auth"
	"github.com/kunalPisolkar24/detectAI/services/users/internal/platform/auth/password"
	"github.com/kunalPisolkar24/detectAI/services/users/internal/platform/auth/token"
	"github.com/kunalPisolkar24/detectAI/services/users/internal/platform/cache/keys"
	"github.com/kunalPisolkar24/detectAI/services/users/internal/platform/cache/lock"
	"github.com/kunalPisolkar24/detectAI/services/users/internal/platform/client/geo"
	"github.com/kunalPisolkar24/detectAI/services/users/internal/repository"
	"github.com/kunalPisolkar24/detectAI/services/users/internal/services"
)

type AuthService struct {
	users         repository.UserRepository
	sessions      repository.SessionRepository
	hasher        password.Hasher
	access        token.AccessIssuer
	refreshTokens *token.RefreshTokens
	accessTTL     time.Duration
	locker        lock.Locker
	lockPolicy    lock.Policy
	locator       geo.Locator
}

func (s *AuthService) Register(ctx context.Context, email, rawPassword, firstName, lastName string, client authmodels.ClientInfo) (services.AuthSession, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	if email == "" || rawPassword == "" || len(rawPassword) > password.MaxPasswordBytes {
		return services.AuthSession{}, services.ErrInvalidInput
	}

	hash, err := s.hasher.Hash(rawPassword)
	if err != nil {
		return services.AuthSession{}, fmt.Errorf("services: hash password: %w", err)
	}

	user := authmodels.User{
		ID:           uuid.New(),
		Email:        email,
		FirstName:    sql.NullString{String: firstName, Valid: firstName != ""},
		LastName:     sql.NullString{String: lastName, Valid: lastName != ""},
		PasswordHash: sql.NullString{String: hash, Valid: true},
	}
	session, err := newSession(ctx, s.refreshTokens, user.ID, client, s.locator)
	if err != nil {
		return services.AuthSession{}, err
	}
	if err := s.sessions.RegisterUser(ctx, user, session, uuid.New()); err != nil {
		return services.AuthSession{}, err
	}

	user.PasswordHash = sql.NullString{}
	return services.AuthSession{SessionID: session.ID, User: user}, nil
}

func (s *AuthService) Login(ctx context.Context, email, rawPassword string, client authmodels.ClientInfo) (services.AuthSession, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	if email == "" || rawPassword == "" || len(rawPassword) > password.MaxPasswordBytes {
		return services.AuthSession{}, services.ErrInvalidCredentials
	}

	credentials, err := s.users.GetCredentialsByEmail(ctx, email)
	if err != nil {
		if errors.Is(err, models.ErrNotFound) {
			return services.AuthSession{}, services.ErrInvalidCredentials
		}
		return services.AuthSession{}, err
	}
	if credentials.PasswordHash == "" {
		return services.AuthSession{}, services.ErrInvalidCredentials
	}

	matches, err := s.hasher.Verify(credentials.PasswordHash, rawPassword)
	if err != nil {
		return services.AuthSession{}, fmt.Errorf("services: verify password: %w", err)
	}
	if !matches {
		return services.AuthSession{}, services.ErrInvalidCredentials
	}

	user, err := s.users.GetUserByID(ctx, credentials.UserID)
	if err != nil {
		return services.AuthSession{}, err
	}

	session, err := newSession(ctx, s.refreshTokens, user.ID, client, s.locator)
	if err != nil {
		return services.AuthSession{}, err
	}
	if err := s.sessions.CreateSession(ctx, session); err != nil {
		return services.AuthSession{}, err
	}

	return services.AuthSession{SessionID: session.ID, User: user}, nil
}

func (s *AuthService) Refresh(ctx context.Context, sessionID uuid.UUID) (services.AccessToken, error) {
	resource := keys.RefreshResource(sessionID.String())
	return lock.Execute(ctx, s.locker, keys.LockKey(resource), s.lockPolicy, func(ctx context.Context) (services.AccessToken, error) {
		lookup, err := s.sessions.GetSessionByID(ctx, sessionID)
		if err != nil {
			return services.AccessToken{}, err
		}
		if lookup.Session.RevokedAt.Valid || !lookup.Session.ExpiresAt.After(time.Now()) {
			return services.AccessToken{}, fmt.Errorf("services: refresh: %w", models.ErrInvalidToken)
		}

		access, _, err := s.access.Issue(lookup.Session.UserID, lookup.TokenVersion)
		if err != nil {
			return services.AccessToken{}, fmt.Errorf("services: issue access token: %w", err)
		}

		rotated, err := s.refreshTokens.New()
		if err != nil {
			return services.AccessToken{}, fmt.Errorf("services: issue refresh token: %w", err)
		}
		if err := s.sessions.RotateSession(
			ctx, sessionID, rotated.Hash, lookup.TokenVersion, rotated.ExpiresAt,
		); err != nil {
			return services.AccessToken{}, err
		}

		return services.AccessToken{Value: access, ExpiresIn: s.accessTTL}, nil
	})
}

func newSession(ctx context.Context, refreshTokens *token.RefreshTokens, userID uuid.UUID, client authmodels.ClientInfo, locator geo.Locator) (authmodels.Session, error) {
	refresh, err := refreshTokens.New()
	if err != nil {
		return authmodels.Session{}, fmt.Errorf("services: issue refresh token: %w", err)
	}

	location, err := locator.Locate(ctx, client.IPAddress)
	if err != nil {
		slog.WarnContext(ctx, "services: geo lookup failed", "error", err)
	}

	return authmodels.Session{
		ID:             uuid.New(),
		UserID:         userID,
		TokenHash:      refresh.Hash,
		ExpiresAt:      refresh.ExpiresAt,
		IPAddress:      client.IPAddress,
		UserAgent:      client.UserAgent,
		Browser:        client.Browser,
		BrowserVersion: client.BrowserVersion,
		OS:             client.OS,
		DeviceType:     client.DeviceType,
		CountryCode:    location.CountryCode,
		City:           location.City,
	}, nil
}
