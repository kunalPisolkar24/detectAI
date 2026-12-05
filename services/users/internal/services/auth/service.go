package auth

import (
	"time"

	"github.com/kunalPisolkar24/detectAI/services/users/internal/platform/auth/password"
	"github.com/kunalPisolkar24/detectAI/services/users/internal/platform/auth/token"
	"github.com/kunalPisolkar24/detectAI/services/users/internal/platform/cache/lock"
	"github.com/kunalPisolkar24/detectAI/services/users/internal/platform/client/geo"
	"github.com/kunalPisolkar24/detectAI/services/users/internal/repository"
	"github.com/kunalPisolkar24/detectAI/services/users/internal/services"
)

func NewAuthService(
	users repository.UserRepository,
	sessions repository.SessionRepository,
	hasher password.Hasher,
	access token.AccessIssuer,
	refreshTokens *token.RefreshTokens,
	accessTTL time.Duration,
	locker lock.Locker,
	lockPolicy lock.Policy,
	locator geo.Locator,
) *AuthService {
	if locator == nil {
		locator = geo.Null{}
	}
	return &AuthService{
		users:         users,
		sessions:      sessions,
		hasher:        hasher,
		access:        access,
		refreshTokens: refreshTokens,
		accessTTL:     accessTTL,
		locker:        locker,
		lockPolicy:    lockPolicy,
		locator:       locator,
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
