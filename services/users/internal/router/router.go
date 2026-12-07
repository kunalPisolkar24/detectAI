// Package router wires the route surface onto the gin engine.
package router

import (
	connectrpc "connectrpc.com/connect"
	"github.com/gin-gonic/gin"

	"github.com/kunalPisolkar24/detectAI/services/users/internal/handlers/interceptors/auth"
	"github.com/kunalPisolkar24/detectAI/services/users/internal/handlers/interceptors/ratelimit"
	"github.com/kunalPisolkar24/detectAI/services/users/internal/handlers/probes"
	"github.com/kunalPisolkar24/detectAI/services/users/internal/platform/db"
	usersv1connect "github.com/kunalPisolkar24/detectAI/services/users/proto/users/usersv1connect"
)

func New(database db.Database, authHandler usersv1connect.AuthServiceHandler, user usersv1connect.UserServiceHandler, payment usersv1connect.PaymentServiceHandler, chat usersv1connect.ChatServiceHandler, inference usersv1connect.InferenceServiceHandler, apiKey string, sessions auth.SessionLookup, rateLimiter *ratelimit.RateLimiter, clientInfo connectrpc.UnaryInterceptorFunc, clientInfoStreaming connectrpc.Interceptor, activity connectrpc.UnaryInterceptorFunc) *gin.Engine {
	gin.SetMode(gin.ReleaseMode)
	r := gin.New()
	r.Use(gin.Logger(), gin.Recovery())

	v1 := r.Group("/api/v1")
	v1.GET("/health", probes.Health)
	v1.GET("/ready", probes.Ready(database))

	interceptors := connectrpc.WithInterceptors(
		auth.NewAPIKeyInterceptor(apiKey),
		auth.NewAPIKeyStreamingInterceptor(apiKey),
		clientInfo,
		clientInfoStreaming,
		auth.NewUserAuthInterceptor(sessions),
		auth.NewUserAuthStreamingInterceptor(sessions),
		activity,
		rateLimiter.Unary(),
		rateLimiter.Streaming(),
	)

	authPath, authServe := usersv1connect.NewAuthServiceHandler(authHandler, interceptors)
	r.Any(authPath+"*any", gin.WrapH(authServe))

	userPath, userHandler := usersv1connect.NewUserServiceHandler(user, interceptors)
	r.Any(userPath+"*any", gin.WrapH(userHandler))

	paymentPath, paymentHandler := usersv1connect.NewPaymentServiceHandler(payment, interceptors)
	r.Any(paymentPath+"*any", gin.WrapH(paymentHandler))

	chatPath, chatHandler := usersv1connect.NewChatServiceHandler(chat, interceptors)
	r.Any(chatPath+"*any", gin.WrapH(chatHandler))

	inferencePath, inferenceHandler := usersv1connect.NewInferenceServiceHandler(inference, interceptors)
	r.Any(inferencePath+"*any", gin.WrapH(inferenceHandler))

	return r
}
