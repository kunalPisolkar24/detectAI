package router

import (
	"github.com/kunalPisolkar24/detectAI/services/payment-webhook/internal/config"
	"github.com/kunalPisolkar24/detectAI/services/payment-webhook/internal/platform/observability"
	"github.com/kunalPisolkar24/detectAI/services/payment-webhook/internal/platform/queue"
)

type Dependencies struct {
	Config    config.Config
	Publisher *queue.Service
	Telemetry observability.Telemetry
}
