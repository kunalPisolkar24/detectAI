package services

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/kunalPisolkar24/detectAI/services/users/internal/auth/token"
	"github.com/kunalPisolkar24/detectAI/services/users/internal/client/geo"
	"github.com/kunalPisolkar24/detectAI/services/users/internal/models"
	"github.com/kunalPisolkar24/detectAI/services/users/internal/repository"
)

var (
	ErrOAuthVerification    = errors.New("services: oauth verification failed")
	ErrOAuthEmailUnverified = errors.New("services: oauth email unverified")
	ErrOAuthProviderLinked  = errors.New("services: oauth provider already linked")
)

type OAuthVerifier interface {
	Verify(ctx context.Context, provider models.Provider, credential string) (models.OAuthProfile, error)
}

type OAuthService struct {
	users         repository.UserRepository
	identities    repository.AuthIdentityRepository
	sessions      repository.SessionRepository
	verifier      OAuthVerifier
	refreshTokens *token.RefreshTokens
	locator       geo.Locator
}

func NewOAuthService(
	users repository.UserRepository,
	identities repository.AuthIdentityRepository,
	sessions repository.SessionRepository,
	verifier OAuthVerifier,
	refreshTokens *token.RefreshTokens,
	locator geo.Locator,
) *OAuthService {
	if locator == nil {
		locator = geo.Null{}
	}
	return &OAuthService{
		users:         users,
		identities:    identities,
		sessions:      sessions,
		verifier:      verifier,
		refreshTokens: refreshTokens,
		locator:       locator,
	}
}

func (s *OAuthService) SignIn(ctx context.Context, provider models.Provider, credential string, client models.ClientInfo) (AuthSession, error) {
	if !provider.IsOAuth() || strings.TrimSpace(credential) == "" {
		return AuthSession{}, ErrInvalidInput
	}

	profile, err := s.verifier.Verify(ctx, provider, credential)
	if err != nil {
		slog.Warn("services: oauth verification failed", "provider", provider, "error", err)
		return AuthSession{}, fmt.Errorf("services: verify oauth: %w", ErrOAuthVerification)
	}

	email := strings.ToLower(strings.TrimSpace(profile.Email))
	if profile.ProviderAccountID == "" || email == "" {
		return AuthSession{}, ErrInvalidInput
	}
	if !profile.EmailVerified {
		return AuthSession{}, ErrOAuthEmailUnverified
	}

	identity, err := s.identities.GetAuthIdentity(ctx, provider, profile.ProviderAccountID)
	if err == nil {
		user, err := s.users.GetUserByID(ctx, identity.UserID)
		if err != nil {
			return AuthSession{}, err
		}
		return s.newSessionFor(ctx, user, client)
	}
	if !errors.Is(err, models.ErrNotFound) {
		return AuthSession{}, err
	}

	user, err := s.users.GetUserByEmail(ctx, email)
	if err == nil {
		return s.linkAndSignIn(ctx, user, provider, profile, email, client)
	}
	if !errors.Is(err, models.ErrNotFound) {
		return AuthSession{}, err
	}
	return s.registerAndSignIn(ctx, provider, profile, email, client)
}

func (s *OAuthService) linkAndSignIn(ctx context.Context, user models.User, provider models.Provider, profile models.OAuthProfile, email string, client models.ClientInfo) (AuthSession, error) {
	err := s.identities.CreateAuthIdentity(ctx, models.Identity{
		ID:                uuid.New(),
		UserID:            user.ID,
		Provider:          provider,
		ProviderAccountID: profile.ProviderAccountID,
		ProviderEmail:     sql.NullString{String: email, Valid: true},
	})
	if err != nil {
		if errors.Is(err, models.ErrConflict) {
			return AuthSession{}, ErrOAuthProviderLinked
		}
		return AuthSession{}, err
	}

	if !user.EmailVerifiedAt.Valid {
		if err := s.users.SetEmailVerified(ctx, user.ID, time.Now()); err != nil {
			return AuthSession{}, err
		}
		user, err = s.users.GetUserByID(ctx, user.ID)
		if err != nil {
			return AuthSession{}, err
		}
	}
	return s.newSessionFor(ctx, user, client)
}

func (s *OAuthService) registerAndSignIn(ctx context.Context, provider models.Provider, profile models.OAuthProfile, email string, client models.ClientInfo) (AuthSession, error) {
	userID := uuid.New()
	session, err := newSession(ctx, s.refreshTokens, userID, client, s.locator)
	if err != nil {
		return AuthSession{}, err
	}

	verifiedAt := time.Now()
	user := models.User{
		ID:              userID,
		Email:           email,
		FirstName:       nullableString(profile.FirstName),
		LastName:        nullableString(profile.LastName),
		Name:            nullableString(profile.Name),
		Image:           nullableString(profile.Image),
		EmailVerifiedAt: sql.NullTime{Time: verifiedAt, Valid: true},
	}
	err = s.sessions.RegisterOAuthUser(ctx, user, session, uuid.New(), verifiedAt, provider, profile.ProviderAccountID)
	if err != nil {
		if errors.Is(err, models.ErrConflict) {
			return s.existingIdentitySession(ctx, provider, profile, client)
		}
		return AuthSession{}, err
	}
	return AuthSession{SessionID: session.ID, User: user}, nil
}

func (s *OAuthService) existingIdentitySession(ctx context.Context, provider models.Provider, profile models.OAuthProfile, client models.ClientInfo) (AuthSession, error) {
	identity, err := s.identities.GetAuthIdentity(ctx, provider, profile.ProviderAccountID)
	if err != nil {
		return AuthSession{}, err
	}
	user, err := s.users.GetUserByID(ctx, identity.UserID)
	if err != nil {
		return AuthSession{}, err
	}
	return s.newSessionFor(ctx, user, client)
}

func (s *OAuthService) newSessionFor(ctx context.Context, user models.User, client models.ClientInfo) (AuthSession, error) {
	session, err := newSession(ctx, s.refreshTokens, user.ID, client, s.locator)
	if err != nil {
		return AuthSession{}, err
	}
	if err := s.sessions.CreateSession(ctx, session); err != nil {
		return AuthSession{}, err
	}
	return AuthSession{SessionID: session.ID, User: user}, nil
}

func nullableString(value string) sql.NullString {
	return sql.NullString{String: value, Valid: value != ""}
}
