package payments

import "github.com/kunalPisolkar24/detectAI/services/users/internal/services"

func NewPaymentService(deps Dependencies) *PaymentService {
	return &PaymentService{
		tx:            deps.Tx,
		events:        deps.Events,
		subscriptions: deps.Subscriptions,
		subWriter:     deps.SubscriptionsWriter,
		transactions:  deps.Transactions,
		methods:       deps.Methods,
		addresses:     deps.Addresses,
		paddle:        deps.Paddle,
		cache:         deps.Cache,
		subCache:      deps.SubscriptionCache,
		telemetry:     deps.Telemetry,
		environment:   deps.Environment,
	}
}

var _ services.PaymentService = (*PaymentService)(nil)
