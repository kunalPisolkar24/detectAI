package boot

import (
	"log/slog"
	"net/http"

	"github.com/kunalPisolkar24/detectAI/services/users/internal/config"
	authhandlers "github.com/kunalPisolkar24/detectAI/services/users/internal/handlers/auth"
	activity "github.com/kunalPisolkar24/detectAI/services/users/internal/handlers/interceptors/activity"
	client "github.com/kunalPisolkar24/detectAI/services/users/internal/handlers/interceptors/client"
	ratelimit "github.com/kunalPisolkar24/detectAI/services/users/internal/handlers/interceptors/ratelimit"
	paymenthandlers "github.com/kunalPisolkar24/detectAI/services/users/internal/handlers/payments"
	"github.com/kunalPisolkar24/detectAI/services/users/internal/platform/auth/password"
	"github.com/kunalPisolkar24/detectAI/services/users/internal/platform/cache/coalescer"
	"github.com/kunalPisolkar24/detectAI/services/users/internal/platform/cache/lock"
	"github.com/kunalPisolkar24/detectAI/services/users/internal/router"
	"github.com/kunalPisolkar24/detectAI/services/users/internal/services/auth"
	authcache "github.com/kunalPisolkar24/detectAI/services/users/internal/services/auth/cache"
	"github.com/kunalPisolkar24/detectAI/services/users/internal/services/payments"
)

func newRouter(cfg config.Config, deps *dependencies) http.Handler {
	policy := lock.NewPolicy(cfg.LockTTL)
	flights := coalescer.NewFlightGroup()

	cachedUsers := newCachedUsers(cfg, deps, policy, flights)
	cachedSessions := newCachedSessions(cfg, deps, policy, flights)
	authService := newAuthService(cfg, deps, cachedUsers, cachedSessions, policy)
	userService := auth.NewUserService(cachedUsers, cachedSessions, cachedUsers)
	oauthService := newOAuthService(deps, cachedUsers, cachedSessions)
	paymentService := payments.NewPaymentService(deps.repo, deps.repo, deps.repo, cachedUsers)

	limits := ratelimit.Limits{Read: cfg.RateLimitReadMax, Write: cfg.RateLimitWriteMax}
	clientInfo := client.NewClientInfoInterceptor()
	activityInterceptor := activity.NewSessionActivityInterceptor(deps.repo, deps.plane.Store, slog.Default())
	return router.New(
		deps.dbClient,
		authhandlers.NewAuth(authService, oauthService),
		authhandlers.NewUser(userService),
		paymenthandlers.NewPayment(paymentService),
		cfg.APIKey,
		cachedSessions,
		deps.plane.Limiter,
		limits,
		clientInfo,
		activityInterceptor,
	)
}

func newCachedUsers(cfg config.Config, deps *dependencies, policy lock.Policy, flights coalescer.Coalescer) *authcache.CachedUsers {
	return authcache.NewCachedUsers(
		deps.repo, deps.plane.Store, deps.plane.Locker, policy, cfg.QueryTimeout, flights,
	)
}

func newCachedSessions(cfg config.Config, deps *dependencies, policy lock.Policy, flights coalescer.Coalescer) *authcache.CachedSessions {
	return authcache.NewCachedSessions(
		deps.repo, deps.plane.Store, deps.plane.Locker, policy, cfg.QueryTimeout, flights,
	)
}

func newAuthService(cfg config.Config, deps *dependencies, users *authcache.CachedUsers, sessions *authcache.CachedSessions, policy lock.Policy) *auth.AuthService {
	return auth.NewAuthService(
		users, sessions, password.New(), deps.access, deps.refresh,
		cfg.AccessTokenTTL, deps.plane.Locker, policy, deps.locator,
	)
}

func newOAuthService(deps *dependencies, users *authcache.CachedUsers, sessions *authcache.CachedSessions) *auth.OAuthService {
	return auth.NewOAuthService(users, deps.repo, sessions, deps.verifier, deps.refresh, deps.locator)
}
