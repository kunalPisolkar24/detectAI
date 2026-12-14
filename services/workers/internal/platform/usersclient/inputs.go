package usersclient

import "github.com/kunalPisolkar24/detectAI/services/workers/internal/platform/observability"

type Dependencies struct {
	BaseURL   string
	APIKey    string
	Telemetry observability.Telemetry
}
