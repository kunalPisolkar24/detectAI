package usage

import "github.com/kunalPisolkar24/detectAI/services/users/internal/platform/observability"

type Dependencies struct {
	Counter       Counter
	Subscriptions Subscriptions
	DailyLimit    int
	Telemetry     observability.Telemetry
	Environment   string
}
