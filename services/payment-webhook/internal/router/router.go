// Package router wires the route surface onto the gin engine.
package router

import (
	"github.com/gin-gonic/gin"

	"github.com/kunalPisolkar24/detectAI/services/payment-webhook/internal/handlers/paddle"
	"github.com/kunalPisolkar24/detectAI/services/payment-webhook/internal/handlers/probes"
	"github.com/kunalPisolkar24/detectAI/services/payment-webhook/internal/platform/observability"
	"github.com/kunalPisolkar24/detectAI/services/payment-webhook/internal/platform/queue"
	"github.com/kunalPisolkar24/detectAI/services/payment-webhook/internal/platform/validator"
)

// New builds the engine; the webhook read bound clamps to the SQS message ceiling.
func New(deps Dependencies) *gin.Engine {
	bound := min(deps.Config.MaxBodyBytes, queue.SQSMessageCeiling)
	r := gin.Default()
	observability.Wire(deps.Telemetry, r)

	v1 := r.Group(pathGroup)
	v1.GET(pathHealth, probes.Health)
	v1.GET(pathReady, probes.Ready)
	v1.POST(pathPaddle, paddle.New(paddle.Dependencies{
		Verifier:  validator.NewPaddle(deps.Config.PaddleSecret),
		MaxBody:   bound,
		Publisher: deps.Publisher,
		Telemetry: deps.Telemetry,
	}).Handle)

	return r
}
