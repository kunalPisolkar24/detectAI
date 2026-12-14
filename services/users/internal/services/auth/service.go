package auth

import (
	"github.com/kunalPisolkar24/detectAI/services/users/internal/platform/client/geo"
	"github.com/kunalPisolkar24/detectAI/services/users/internal/services"
)

func NewAuthService(deps Dependencies) *AuthService {
	if deps.Locator == nil {
		deps.Locator = geo.Null{}
	}
	return &AuthService{
		users:      deps.Users,
		sessions:   deps.Sessions,
		hasher:     deps.Hasher,
		sessionTTL: deps.SessionTTL,
		locator:    deps.Locator,
	}
}

func NewUserService(deps UserDependencies) *UserService {
	return &UserService{
		users:    deps.Users,
		sessions: deps.Sessions,
		cache:    deps.Cache,
	}
}

func NewOAuthService(deps OAuthDependencies) *OAuthService {
	if deps.Locator == nil {
		deps.Locator = geo.Null{}
	}
	return &OAuthService{
		users:      deps.Users,
		identities: deps.Identities,
		sessions:   deps.Sessions,
		verifier:   deps.Verifier,
		sessionTTL: deps.SessionTTL,
		locator:    deps.Locator,
	}
}

var (
	_ services.AuthService  = (*AuthService)(nil)
	_ services.UserService  = (*UserService)(nil)
	_ services.OAuthService = (*OAuthService)(nil)
)
