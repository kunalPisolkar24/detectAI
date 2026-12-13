// Package paddle is the outbound client for the Paddle Billing API,
// spoken to over HTTPS with bearer auth.
package paddle

import (
	"context"
	"time"
)

type Client interface {
	GetInvoiceURL(ctx context.Context, environment, transactionID string) (InvoiceURL, error)
	GetPaymentMethod(ctx context.Context, environment, customerID, paymentMethodID string) (*PaymentMethod, error)
}

type InvoiceURL struct {
	URL       string
	ExpiresAt time.Time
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
