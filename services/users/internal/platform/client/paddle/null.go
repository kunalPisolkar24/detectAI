package paddle

import (
	"context"
	"errors"

	"connectrpc.com/connect"
)

var errNotConfigured = errors.New("paddle client not configured")

func unavailable() error {
	return connect.NewError(connect.CodeUnavailable, errNotConfigured)
}

// Null is the client installed when no Paddle API key is configured.
type Null struct{}

func (Null) GetInvoiceURL(context.Context, string, string) (InvoiceURL, error) {
	return InvoiceURL{}, unavailable()
}

func (Null) GetPaymentMethod(context.Context, string, string, string) (*PaymentMethod, error) {
	return nil, unavailable()
}
