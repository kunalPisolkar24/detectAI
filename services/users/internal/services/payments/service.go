package payments

import (
	"context"

	"github.com/google/uuid"

	paymentmodels "github.com/kunalPisolkar24/detectAI/services/users/internal/models/payments"
	"github.com/kunalPisolkar24/detectAI/services/users/internal/platform/client/paddle"
	"github.com/kunalPisolkar24/detectAI/services/users/internal/repository"
	"github.com/kunalPisolkar24/detectAI/services/users/internal/services"
)

// outcomeRecorder is the telemetry seam ProcessBatch records outcomes on.
type outcomeRecorder interface {
	RecordPaymentEventOutcome(outcome string)
}

type SubscriptionLister interface {
	ListPaymentSubscriptionsForUser(ctx context.Context, userID uuid.UUID) ([]paymentmodels.PaymentSubscription, error)
}

func NewPaymentService(
	tx repository.Transactor,
	events repository.PaymentEventRepository,
	subscriptions SubscriptionLister,
	transactions repository.PaymentTransactionRepository,
	methods repository.PaymentMethodRepository,
	addresses repository.PaymentAddressRepository,
	paddleClient paddle.Client,
	cache services.UserCacheInvalidator,
	subscriptionCache services.UserCacheInvalidator,
	telemetry outcomeRecorder,
	environment string,
) *PaymentService {
	return &PaymentService{
		tx:            tx,
		events:        events,
		subscriptions: subscriptions,
		transactions:  transactions,
		methods:       methods,
		addresses:     addresses,
		paddle:        paddleClient,
		cache:         cache,
		subCache:      subscriptionCache,
		telemetry:     telemetry,
		environment:   environment,
	}
}
