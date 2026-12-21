// Package router wires the route surface onto the gin engine.
package router

import (
	"time"

	"github.com/gin-contrib/zap"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

	"github.com/kunalPisolkar24/detectAI/services/payment-webhook/internal/handlers/paddle"
	"github.com/kunalPisolkar24/detectAI/services/payment-webhook/internal/handlers/probes"
	"github.com/kunalPisolkar24/detectAI/services/payment-webhook/internal/platform/observability"
	"github.com/kunalPisolkar24/detectAI/services/payment-webhook/internal/platform/queue"
	"github.com/kunalPisolkar24/detectAI/services/payment-webhook/internal/platform/validator"
)

// New builds the engine; the webhook read bound clamps to the SQS message ceiling.
func New(deps Dependencies) *gin.Engine {
	gin.SetMode(gin.ReleaseMode)
	logger := deps.Logger
	if logger == nil {
		logger = zap.NewNop()
	}
	bound := min(deps.Config.MaxBodyBytes, queue.SQSMessageCeiling)
	// The trace middleware is registered first so its span brackets the
	// recovery: a panic the recovery absorbs would otherwise leave the span
	// open and the crash untraced.
	r := gin.New()
	observability.Wire(deps.Telemetry, r)
	r.Use(ginzap.GinzapWithConfig(logger, &ginzap.Config{
		TimeFormat: time.RFC3339,
		UTC:        true,
		SkipPaths:  []string{pathGroup + pathHealth, pathGroup + pathReady},
	}), ginzap.RecoveryWithZap(logger, true))

	v1 := r.Group(pathGroup)
	v1.GET(pathHealth, probes.Health)
	v1.GET(pathReady, probes.Ready)
	v1.POST(pathPaddle, paddle.New(paddle.Dependencies{
		Verifier:  validator.NewPaddle(deps.Config.PaddleSecret),
		MaxBody:   bound,
		Publisher: deps.Publisher,
		Telemetry: deps.Telemetry,
		Logger:    logger,
	}).Handle)

	return r
}
