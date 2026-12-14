package boot

import (
	"log/slog"
	"net/http"

	"github.com/kunalPisolkar24/detectAI/services/users/internal/config"
	authhandlers "github.com/kunalPisolkar24/detectAI/services/users/internal/handlers/auth"
	chathandlers "github.com/kunalPisolkar24/detectAI/services/users/internal/handlers/chats"
	inferencehandlers "github.com/kunalPisolkar24/detectAI/services/users/internal/handlers/inference"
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
	chatsservice "github.com/kunalPisolkar24/detectAI/services/users/internal/services/chats"
	inferenceservice "github.com/kunalPisolkar24/detectAI/services/users/internal/services/inference"
	"github.com/kunalPisolkar24/detectAI/services/users/internal/services/payments"
	paymentscache "github.com/kunalPisolkar24/detectAI/services/users/internal/services/payments/cache"
	usageservice "github.com/kunalPisolkar24/detectAI/services/users/internal/services/usage"
)

func newRouter(cfg config.Config, deps *dependencies) http.Handler {
	policy := lock.NewPolicy(cfg.LockTTL)
	flights := coalescer.NewFlightGroup()

	cachedUsers := newCachedUsers(cfg, deps, policy, flights)
	cachedSessions := newCachedSessions(cfg, deps, policy, flights)
	authService := newAuthService(cfg, deps, cachedUsers, cachedSessions)
	userService := auth.NewUserService(cachedUsers, cachedSessions, cachedUsers)
	oauthService := newOAuthService(cfg, deps, cachedUsers, cachedSessions)
	cachedSubscriptions := paymentscache.NewCachedSubscriptions(deps.repo, deps.plane.Store, deps.plane.Locker, policy, cfg.QueryTimeout, flights, deps.telemetry)
	paymentService := payments.NewPaymentService(deps.repo, deps.repo, cachedSubscriptions, deps.repo, deps.repo, deps.repo, deps.paddleClient, cachedUsers, cachedSubscriptions, deps.telemetry, cfg.PaddleEnvironment)
	chatsService := chatsservice.NewService(deps.chatsClient)
	usageService := usageservice.NewService(deps.repo, cachedSubscriptions, cfg.UsageDailyLimit, deps.telemetry, cfg.PaddleEnvironment)
	inferenceService := inferenceservice.NewService(deps.inferenceClient, usageService)

	limits := ratelimit.Limits{Read: cfg.RateLimitReadMax, Write: cfg.RateLimitWriteMax}
	rateLimiter := ratelimit.NewRateLimiter(deps.plane.Limiter, limits, slog.Default(), deps.telemetry)
	clientInfo := client.NewClientInfoInterceptor()
	clientInfoStreaming := client.NewClientInfoStreamingInterceptor()
	activityInterceptor := activity.NewSessionActivityInterceptor(deps.repo, deps.plane.Store, slog.Default(), cfg.SessionTTL, cfg.SessionMaxLifetime)
	return router.New(
		deps.dbClient,
		authhandlers.NewAuth(authService, oauthService),
		authhandlers.NewUser(userService, usageService, oauthService),
		paymenthandlers.NewPayment(paymentService),
		paymenthandlers.NewWorker(paymentService),
		chathandlers.NewChat(chatsService),
		inferencehandlers.NewInference(inferenceService),
		cfg.APIKey,
		cachedSessions,
		rateLimiter,
		clientInfo,
		clientInfoStreaming,
		activityInterceptor,
		deps.telemetry,
	)
}

func newCachedUsers(cfg config.Config, deps *dependencies, policy lock.Policy, flights coalescer.Coalescer) *authcache.CachedUsers {
	return authcache.NewCachedUsers(
		deps.repo, deps.plane.Store, deps.plane.Locker, policy, cfg.QueryTimeout, flights, deps.telemetry,
	)
}

func newCachedSessions(cfg config.Config, deps *dependencies, policy lock.Policy, flights coalescer.Coalescer) *authcache.CachedSessions {
	return authcache.NewCachedSessions(
		deps.repo, deps.plane.Store, deps.plane.Locker, policy, cfg.QueryTimeout, flights, deps.telemetry,
	)
}

func newAuthService(cfg config.Config, deps *dependencies, users *authcache.CachedUsers, sessions *authcache.CachedSessions) *auth.AuthService {
	return auth.NewAuthService(
		users, sessions, password.New(), cfg.SessionTTL, deps.locator,
	)
}

func newOAuthService(cfg config.Config, deps *dependencies, users *authcache.CachedUsers, sessions *authcache.CachedSessions) *auth.OAuthService {
	return auth.NewOAuthService(users, deps.repo, sessions, deps.verifier, cfg.SessionTTL, deps.locator)
}
