package paddle

import (
	"go.uber.org/zap"

	"github.com/kunalPisolkar24/detectAI/services/payment-webhook/internal/platform/observability"
	"github.com/kunalPisolkar24/detectAI/services/payment-webhook/internal/platform/queue"
	"github.com/kunalPisolkar24/detectAI/services/payment-webhook/internal/platform/validator"
)

type Dependencies struct {
	Verifier  *validator.Paddle
	MaxBody   int64
	Publisher *queue.Service
	Telemetry observability.Telemetry
	Logger    *zap.Logger
}
