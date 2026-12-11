package auth

import (
	"github.com/kunalPisolkar24/detectAI/services/users/internal/platform/auth/password"
	"github.com/kunalPisolkar24/detectAI/services/users/internal/platform/client/geo"
	"github.com/kunalPisolkar24/detectAI/services/users/internal/repository"
	"github.com/kunalPisolkar24/detectAI/services/users/internal/services"
)

func NewAuthService(
	users repository.UserRepository,
	sessions repository.SessionRepository,
	hasher password.Hasher,
	locator geo.Locator,
) *AuthService {
	if locator == nil {
		locator = geo.Null{}
	}
	return &AuthService{
		users:    users,
		sessions: sessions,
		hasher:   hasher,
		locator:  locator,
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
