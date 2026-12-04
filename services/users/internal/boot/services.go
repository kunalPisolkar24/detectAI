package boot

import (
	"log/slog"
	"net/http"

	"github.com/kunalPisolkar24/detectAI/services/users/internal/auth/password"
	"github.com/kunalPisolkar24/detectAI/services/users/internal/cache/coalescer"
	"github.com/kunalPisolkar24/detectAI/services/users/internal/cache/lock"
	"github.com/kunalPisolkar24/detectAI/services/users/internal/config"
	"github.com/kunalPisolkar24/detectAI/services/users/internal/handlers"
	"github.com/kunalPisolkar24/detectAI/services/users/internal/router"
	"github.com/kunalPisolkar24/detectAI/services/users/internal/services"
)

func newRouter(cfg config.Config, deps *dependencies) http.Handler {
	policy := lock.NewPolicy(cfg.LockTTL)
	flights := coalescer.NewFlightGroup()

	cachedUsers := newCachedUsers(cfg, deps, policy, flights)
	cachedSessions := newCachedSessions(cfg, deps, policy, flights)
	authService := newAuthService(cfg, deps, cachedUsers, cachedSessions, policy)
	userService := services.NewUserService(cachedUsers, cachedSessions, cachedUsers)
	oauthService := newOAuthService(deps, cachedUsers, cachedSessions)
	paymentService := services.NewPaymentService(deps.repo, deps.repo, deps.repo, cachedUsers)

	limits := handlers.Limits{Read: cfg.RateLimitReadMax, Write: cfg.RateLimitWriteMax}
	clientInfo := handlers.NewClientInfoInterceptor()
	activity := handlers.NewSessionActivityInterceptor(deps.repo, deps.plane.Store, slog.Default())
	return router.New(
		deps.dbClient,
		handlers.NewAuth(authService, oauthService),
		handlers.NewUser(userService),
		handlers.NewPayment(paymentService),
		cfg.APIKey,
		cachedSessions,
		deps.plane.Limiter,
		limits,
		clientInfo,
		activity,
	)
}

func newCachedUsers(cfg config.Config, deps *dependencies, policy lock.Policy, flights coalescer.Coalescer) *services.CachedUsers {
	return services.NewCachedUsers(
		deps.repo, deps.plane.Store, deps.plane.Locker, policy, cfg.QueryTimeout, flights,
	)
}

func newCachedSessions(cfg config.Config, deps *dependencies, policy lock.Policy, flights coalescer.Coalescer) *services.CachedSessions {
	return services.NewCachedSessions(
		deps.repo, deps.plane.Store, deps.plane.Locker, policy, cfg.QueryTimeout, flights,
	)
}

func newAuthService(cfg config.Config, deps *dependencies, users *services.CachedUsers, sessions *services.CachedSessions, policy lock.Policy) *services.AuthService {
	return services.NewAuthService(
		users, sessions, password.New(), deps.access, deps.refresh,
		cfg.AccessTokenTTL, deps.plane.Locker, policy, deps.locator,
	)
}

func newOAuthService(deps *dependencies, users *services.CachedUsers, sessions *services.CachedSessions) *services.OAuthService {
	return services.NewOAuthService(users, deps.repo, sessions, deps.verifier, deps.refresh, deps.locator)
}
