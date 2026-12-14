// Package paddle is the outbound client for the Paddle Billing API,
// spoken to over HTTPS with bearer auth.
package paddle

import (
	"context"
	"time"
)

const (
	EffectiveNextBillingPeriod = "next_billing_period"
	EffectiveImmediately       = "immediately"

	OnResumeStartNewBillingPeriod         = "start_new_billing_period"
	OnResumeContinueExistingBillingPeriod = "continue_existing_billing_period"
)

type Client interface {
	GetInvoiceURL(ctx context.Context, environment, transactionID string) (InvoiceURL, error)
	GetPaymentMethod(ctx context.Context, environment, customerID, paymentMethodID string) (*PaymentMethod, error)
	CancelSubscription(ctx context.Context, environment, subscriptionID, effectiveFrom string) (Subscription, error)
	PauseSubscription(ctx context.Context, environment, subscriptionID, effectiveFrom string, resumeAt time.Time, onResume string) (Subscription, error)
	ResumeSubscription(ctx context.Context, environment, subscriptionID, effectiveFrom, onResume string) (Subscription, error)
	RemoveScheduledChange(ctx context.Context, environment, subscriptionID string) (Subscription, error)
}

type InvoiceURL struct {
	URL       string
	ExpiresAt time.Time
}

type ScheduledChange struct {
	Action      string
	EffectiveAt time.Time
	ResumeAt    time.Time
}

type Subscription struct {
	ID                 string
	Status             string
	ScheduledChange    *ScheduledChange
	CurrentPeriodStart time.Time
	CurrentPeriodEnd   time.Time
	NextBilledAt       time.Time
	CanceledAt         time.Time
	PausedAt           time.Time
}

type PaymentMethod struct {
	ID          string
	CustomerID  string
	AddressID   string
	Type        string
	Brand       string
	Last4       string
	ExpiryMonth int32
	ExpiryYear  int32
	PaypalEmail string
}
