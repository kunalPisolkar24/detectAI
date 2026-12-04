package payments

import (
	"github.com/kunalPisolkar24/detectAI/services/users/internal/repository"
	"github.com/kunalPisolkar24/detectAI/services/users/internal/services"
)

func NewPaymentService(
	tx repository.Transactor,
	events repository.PaymentEventRepository,
	subscriptions repository.PaymentSubscriptionRepository,
	cache services.UserCacheInvalidator,
) *PaymentService {
	return &PaymentService{
		tx:            tx,
		events:        events,
		subscriptions: subscriptions,
		cache:         cache,
	}
}
