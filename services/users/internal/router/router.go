// Package router wires the route surface onto the gin engine.
package router

import (
	"log/slog"

	connectrpc "connectrpc.com/connect"
	"github.com/gin-gonic/gin"

	"github.com/kunalPisolkar24/detectAI/services/users/internal/handlers/interceptors/auth"
	"github.com/kunalPisolkar24/detectAI/services/users/internal/handlers/interceptors/ratelimit"
	"github.com/kunalPisolkar24/detectAI/services/users/internal/handlers/probes"
	"github.com/kunalPisolkar24/detectAI/services/users/internal/platform/cache/limiter"
	"github.com/kunalPisolkar24/detectAI/services/users/internal/platform/db"
	usersv1connect "github.com/kunalPisolkar24/detectAI/services/users/proto/usersv1connect"
)

func New(database db.Database, authHandler usersv1connect.AuthServiceHandler, user usersv1connect.UserServiceHandler, payment usersv1connect.PaymentServiceHandler, apiKey string, sessions auth.SessionLookup, rateLimiter limiter.Limiter, limits ratelimit.Limits, clientInfo connectrpc.UnaryInterceptorFunc, activity connectrpc.UnaryInterceptorFunc) *gin.Engine {
	gin.SetMode(gin.ReleaseMode)
	r := gin.New()
	r.Use(gin.Logger(), gin.Recovery())

	v1 := r.Group("/api/v1")
	v1.GET("/health", probes.Health)
	v1.GET("/ready", probes.Ready(database))

	interceptors := connectrpc.WithInterceptors(
		auth.NewAPIKeyInterceptor(apiKey),
		clientInfo,
		auth.NewUserAuthInterceptor(sessions),
		activity,
		ratelimit.NewRateLimitInterceptor(rateLimiter, limits, slog.Default()),
	)

	authPath, authServe := usersv1connect.NewAuthServiceHandler(authHandler, interceptors)
	r.Any(authPath+"*any", gin.WrapH(authServe))

	userPath, userHandler := usersv1connect.NewUserServiceHandler(user, interceptors)
	r.Any(userPath+"*any", gin.WrapH(userHandler))

	paymentPath, paymentHandler := usersv1connect.NewPaymentServiceHandler(payment, interceptors)
	r.Any(paymentPath+"*any", gin.WrapH(paymentHandler))

	return r
}
