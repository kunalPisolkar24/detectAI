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
	"github.com/kunalPisolkar24/detectAI/services/users/internal/platform/client/geo"
	authrepo "github.com/kunalPisolkar24/detectAI/services/users/internal/repository/auth"
	"github.com/kunalPisolkar24/detectAI/services/users/internal/services"
)

type AuthService struct {
	users      authrepo.UserRepository
	sessions   authrepo.SessionRepository
	hasher     password.Hasher
	sessionTTL time.Duration
	locator    geo.Locator
}

func (s *AuthService) Register(ctx context.Context, in services.RegisterInput) (services.AuthSession, error) {
	email, rawPassword, firstName, lastName, client := in.Email, in.Password, in.FirstName, in.LastName, in.Client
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
	session, err := newSession(ctx, user.ID, client, s.locator, s.sessionTTL)
	if err != nil {
		return services.AuthSession{}, err
	}
	if err := s.sessions.RegisterUser(ctx, user, session, uuid.New()); err != nil {
		return services.AuthSession{}, err
	}

	user.PasswordHash = sql.NullString{}
	return services.AuthSession{SessionID: session.ID, User: user}, nil
}

func (s *AuthService) Login(ctx context.Context, in services.LoginInput) (services.AuthSession, error) {
	email, rawPassword, client := in.Email, in.Password, in.Client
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

	session, err := newSession(ctx, user.ID, client, s.locator, s.sessionTTL)
	if err != nil {
		return services.AuthSession{}, err
	}
	if err := s.sessions.CreateSession(ctx, session); err != nil {
		return services.AuthSession{}, err
	}

	return services.AuthSession{SessionID: session.ID, User: user}, nil
}

func newSession(ctx context.Context, userID uuid.UUID, client authmodels.ClientInfo, locator geo.Locator, sessionTTL time.Duration) (authmodels.Session, error) {
	location, err := locator.Locate(ctx, client.IPAddress)
	if err != nil {
		slog.WarnContext(ctx, "services: geo lookup failed", "error", err)
	}

	return authmodels.Session{
		ID:             uuid.New(),
		UserID:         userID,
		ExpiresAt:      time.Now().UTC().Add(sessionTTL),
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
