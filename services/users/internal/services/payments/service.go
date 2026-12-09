package payments

import (
	"github.com/kunalPisolkar24/detectAI/services/users/internal/repository"
	"github.com/kunalPisolkar24/detectAI/services/users/internal/services"
)

// outcomeRecorder is the telemetry seam ProcessBatch records outcomes on.
type outcomeRecorder interface {
	RecordPaymentEventOutcome(outcome string)
}

func NewPaymentService(
	tx repository.Transactor,
	events repository.PaymentEventRepository,
	subscriptions repository.PaymentSubscriptionRepository,
	cache services.UserCacheInvalidator,
	telemetry outcomeRecorder,
) *PaymentService {
	return &PaymentService{
		tx:            tx,
		events:        events,
		subscriptions: subscriptions,
		cache:         cache,
		telemetry:     telemetry,
	}
}
