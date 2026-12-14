package auth

import (
	"time"

	"github.com/kunalPisolkar24/detectAI/services/users/internal/platform/auth/password"
	"github.com/kunalPisolkar24/detectAI/services/users/internal/platform/client/geo"
	"github.com/kunalPisolkar24/detectAI/services/users/internal/repository"
	"github.com/kunalPisolkar24/detectAI/services/users/internal/services"
)

func NewAuthService(
	users repository.UserRepository,
	sessions repository.SessionRepository,
	hasher password.Hasher,
	sessionTTL time.Duration,
	locator geo.Locator,
) *AuthService {
	if locator == nil {
		locator = geo.Null{}
	}
	return &AuthService{
		users:      users,
		sessions:   sessions,
		hasher:     hasher,
		sessionTTL: sessionTTL,
		locator:    locator,
	}
}

func NewUserService(
	users repository.UserRepository,
	sessions repository.SessionRepository,
	cache services.UserCacheInvalidator,
) *UserService {
	return &UserService{
		users:    users,
		sessions: sessions,
		cache:    cache,
	}
}
