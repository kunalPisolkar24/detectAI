package paddle

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"

	"github.com/kunalPisolkar24/detectAI/services/users/internal/models"
	"github.com/kunalPisolkar24/detectAI/services/users/internal/platform/observability"
)

const maxResponseBytes = 1 << 20

type client struct {
	apiKey    string
	timeout   time.Duration
	http      *http.Client
	telemetry observability.Telemetry
}

func New(apiKey string, timeout time.Duration, telemetry observability.Telemetry) (Client, error) {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.MaxIdleConnsPerHost = 4
	return &client{
		apiKey:    apiKey,
		timeout:   timeout,
		http:      &http.Client{Transport: transport},
		telemetry: telemetry,
	}, nil
}

func baseURL(environment string) (string, error) {
	switch environment {
	case "production":
		return "https://api.paddle.com", nil
	case "sandbox":
		return "https://api.sandbox.paddle.com", nil
	default:
		return "", fmt.Errorf("paddle: unknown environment %q", environment)
	}
}

func (c *client) GetInvoiceURL(ctx context.Context, environment, transactionID string) (InvoiceURL, error) {
	path := "/transactions/" + url.PathEscape(transactionID) + "/invoice?disposition=attachment"
	var out struct {
		Data struct {
			URL string `json:"url"`
		} `json:"data"`
	}
	header, err := c.do(ctx, "get_invoice_url", environment, path, &out)
	if err != nil {
		return InvoiceURL{}, err
	}
	if out.Data.URL == "" {
		return InvoiceURL{}, fmt.Errorf("paddle: invoice response missing url")
	}
	expiresAt := time.Now().UTC().Add(time.Hour)
	if raw := header.Get("Expires"); raw != "" {
		if parsed, err := http.ParseTime(raw); err == nil {
			expiresAt = parsed
		}
	}
	return InvoiceURL{URL: out.Data.URL, ExpiresAt: expiresAt}, nil
}

func (c *client) GetPaymentMethod(ctx context.Context, environment, customerID, paymentMethodID string) (*PaymentMethod, error) {
	path := "/customers/" + url.PathEscape(customerID) + "/payment-methods/" + url.PathEscape(paymentMethodID)
	var out struct {
		Data struct {
			ID         string `json:"id"`
			CustomerID string `json:"customer_id"`
			AddressID  string `json:"address_id"`
			Type       string `json:"type"`
			Card       *struct {
				Type        string `json:"type"`
				Last4       string `json:"last4"`
				ExpiryMonth int32  `json:"expiry_month"`
				ExpiryYear  int32  `json:"expiry_year"`
			} `json:"card"`
			Paypal *struct {
				Email string `json:"email"`
			} `json:"paypal"`
		} `json:"data"`
	}
	if _, err := c.do(ctx, "get_payment_method", environment, path, &out); err != nil {
		return nil, err
	}
	method := &PaymentMethod{
		ID:         out.Data.ID,
		CustomerID: out.Data.CustomerID,
		AddressID:  out.Data.AddressID,
		Type:       out.Data.Type,
	}
	if out.Data.Card != nil {
		method.Brand = out.Data.Card.Type
		method.Last4 = out.Data.Card.Last4
		method.ExpiryMonth = out.Data.Card.ExpiryMonth
		method.ExpiryYear = out.Data.Card.ExpiryYear
	}
	if out.Data.Paypal != nil {
		method.PaypalEmail = out.Data.Paypal.Email
	}
	return method, nil
}

func (c *client) do(ctx context.Context, procedure, environment, path string, out any) (http.Header, error) {
	start := time.Now()
	record := func(code string) {
		if c.telemetry != nil {
			c.telemetry.RecordDownstream(observability.DownstreamPaddle, procedure, code, time.Since(start))
		}
	}
	base, err := baseURL(environment)
	if err != nil {
		record("internal")
		return nil, err
	}
	if c.timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, c.timeout)
		defer cancel()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+path, nil)
	if err != nil {
		record("internal")
		return nil, fmt.Errorf("paddle: %s: %w", procedure, err)
	}
	req.Header.Set("Authorization", "Bearer "+c.apiKey)
	req.Header.Set("Accept", "application/json")

	resp, err := c.http.Do(req)
	if err != nil {
		record("unavailable")
		return nil, fmt.Errorf("paddle: %s: %w: %w", procedure, models.ErrUnavailable, err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes+1))
	if err != nil {
		record("unavailable")
		return nil, fmt.Errorf("paddle: %s: %w: %w", procedure, models.ErrUnavailable, err)
	}
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		record("ok")
		if out != nil {
			if err := json.Unmarshal(body, out); err != nil {
				return resp.Header, fmt.Errorf("paddle: %s: decode response: %w", procedure, err)
			}
		}
		return resp.Header, nil
	}

	code := paddleErrorCode(body)
	switch {
	case resp.StatusCode == http.StatusNotFound:
		record("not_found")
		return resp.Header, fmt.Errorf("paddle: %s: %s: %w", procedure, code, models.ErrNotFound)
	case resp.StatusCode == http.StatusConflict:
		record("conflict")
		return resp.Header, fmt.Errorf("paddle: %s: %s: %w", procedure, code, models.ErrConflict)
	case resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500:
		record("unavailable")
		return resp.Header, fmt.Errorf("paddle: %s: %s: %w", procedure, code, models.ErrUnavailable)
	default:
		record("internal")
		return resp.Header, fmt.Errorf("paddle: %s: status %d: %s", procedure, resp.StatusCode, code)
	}
}

func paddleErrorCode(body []byte) string {
	var payload struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	if err := json.Unmarshal(body, &payload); err == nil && payload.Error.Code != "" {
		return payload.Error.Code
	}
	return "unknown_error"
}
