package payments

import (
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	eventSubscriptionCreated   = "subscription.created"
	eventSubscriptionUpdated   = "subscription.updated"
	eventSubscriptionActivated = "subscription.activated"
	eventSubscriptionCanceled  = "subscription.canceled"
	eventUserCancel            = "user.cancel_subscription"
)

type paddleEvent struct {
	EventID              string
	EventType            string
	OccurredAt           string
	Status               string
	CustomerID           string
	SubscriptionID       string
	TransactionID        string
	AddressID            string
	PriceID              string
	Email                string
	CurrencyCode         string
	Origin               string
	InvoiceNumber        string
	SubtotalMinor        int64
	DiscountMinor        int64
	TaxMinor             int64
	TotalMinor           int64
	CurrentPeriodStart   time.Time
	CurrentPeriodEnd     time.Time
	NextBilledAt         time.Time
	ScheduledAction      string
	ScheduledEffectiveAt time.Time
	ScheduledResumeAt    time.Time
	CanceledAt           time.Time
	PausedAt             time.Time
	StartedAt            time.Time
	BilledAt             time.Time
	UserID               string
	CountryCode          string
	FirstLine            string
	SecondLine           string
	Region               string
	City                 string
	PostalCode           string
	Description          string
	AddressStatus        string
	PaymentMethodID      string
	PaymentMethodType    string
	PaymentMethodOrigin  string
	SavedAt              time.Time
	CardBrand            string
	CardLast4            string
	CardExpiryMonth      int32
	CardExpiryYear       int32
	PaypalEmail          string
}

type paddleItem struct {
	Price struct {
		ID string `json:"id"`
	} `json:"price"`
}

type paddlePayload struct {
	EventID    string `json:"event_id"`
	EventType  string `json:"event_type"`
	OccurredAt string `json:"occurred_at"`

	Data struct {
		ID                   string       `json:"id"`
		SubscriptionID       string       `json:"subscription_id"`
		TransactionID        string       `json:"transaction_id"`
		CustomerID           string       `json:"customer_id"`
		AddressID            string       `json:"address_id"`
		Status               string       `json:"status"`
		Email                string       `json:"email"`
		CurrencyCode         string       `json:"currency_code"`
		Origin               string       `json:"origin"`
		InvoiceNumber        string       `json:"invoice_number"`
		Subtotal             string       `json:"subtotal"`
		Discount             string       `json:"discount"`
		Tax                  string       `json:"tax"`
		Total                string       `json:"total"`
		UserID               string       `json:"userId"`
		PaddleSubscriptionID string       `json:"paddleSubscriptionId"`
		Items                []paddleItem `json:"items"`
		CurrentBillingPeriod struct {
			StartsAt string `json:"starts_at"`
			EndsAt   string `json:"ends_at"`
		} `json:"current_billing_period"`
		ScheduledChange struct {
			Action      string `json:"action"`
			EffectiveAt string `json:"effective_at"`
			ResumeAt    string `json:"resume_at"`
		} `json:"scheduled_change"`
		CustomData struct {
			UserID    string `json:"user_id"`
			UserIDAlt string `json:"userId"`
		} `json:"custom_data"`
		NextBilledAt string `json:"next_billed_at"`
		CanceledAt   string `json:"canceled_at"`
		PausedAt     string `json:"paused_at"`
		StartedAt    string `json:"started_at"`
		BilledAt     string `json:"billed_at"`
		CountryCode  string `json:"country_code"`
		FirstLine    string `json:"first_line"`
		SecondLine   string `json:"second_line"`
		Region       string `json:"region"`
		City         string `json:"city"`
		PostalCode   string `json:"postal_code"`
		Description  string `json:"description"`
		Type         string `json:"type"`
		SavedAt      string `json:"saved_at"`
		Card         *struct {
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

func parsePaddleEvent(payload []byte) (paddleEvent, error) {
	var raw paddlePayload
	if err := json.Unmarshal(payload, &raw); err != nil {
		return paddleEvent{}, fmt.Errorf("services: parse payment event: %w", err)
	}
	data := raw.Data
	subtotal, err := parseAmount(data.Subtotal)
	if err != nil {
		return paddleEvent{}, err
	}
	discount, err := parseAmount(data.Discount)
	if err != nil {
		return paddleEvent{}, err
	}
	tax, err := parseAmount(data.Tax)
	if err != nil {
		return paddleEvent{}, err
	}
	total, err := parseAmount(data.Total)
	if err != nil {
		return paddleEvent{}, err
	}
	event := paddleEvent{
		EventID:         strings.TrimSpace(raw.EventID),
		EventType:       strings.TrimSpace(raw.EventType),
		OccurredAt:      strings.TrimSpace(raw.OccurredAt),
		Status:          strings.ToLower(strings.TrimSpace(data.Status)),
		CustomerID:      firstNonEmpty(data.CustomerID, prefixedID(data.ID, "ctm_")),
		TransactionID:   firstNonEmpty(data.TransactionID, prefixedID(data.ID, "txn_")),
		PriceID:         priceID(data.Items),
		Email:           data.Email,
		CurrencyCode:    strings.ToUpper(strings.TrimSpace(data.CurrencyCode)),
		SubtotalMinor:   subtotal,
		DiscountMinor:   discount,
		TaxMinor:        tax,
		TotalMinor:      total,
		UserID:          firstNonEmpty(data.CustomData.UserID, data.CustomData.UserIDAlt, data.UserID),
		ScheduledAction: strings.ToLower(strings.TrimSpace(data.ScheduledChange.Action)),
	}
	event.SubscriptionID = firstNonEmpty(data.SubscriptionID, prefixedID(data.ID, "sub_"), data.PaddleSubscriptionID)
	event.AddressID = firstNonEmpty(data.AddressID, prefixedID(data.ID, "add_"))
	event.Origin = strings.TrimSpace(data.Origin)
	event.InvoiceNumber = strings.TrimSpace(data.InvoiceNumber)
	event.CurrentPeriodStart = parseTime(data.CurrentBillingPeriod.StartsAt)
	event.CurrentPeriodEnd = parseTime(data.CurrentBillingPeriod.EndsAt)
	if event.ScheduledAction != "" {
		event.ScheduledEffectiveAt = parseTime(data.ScheduledChange.EffectiveAt)
		event.ScheduledResumeAt = parseTime(data.ScheduledChange.ResumeAt)
		if event.CurrentPeriodEnd.IsZero() {
			event.CurrentPeriodEnd = event.ScheduledEffectiveAt
		}
	}
	event.NextBilledAt = parseTime(data.NextBilledAt)
	event.CanceledAt = parseTime(data.CanceledAt)
	event.PausedAt = parseTime(data.PausedAt)
	event.StartedAt = parseTime(data.StartedAt)
	event.BilledAt = parseTime(data.BilledAt)
	event.CountryCode = strings.ToUpper(strings.TrimSpace(data.CountryCode))
	event.FirstLine = strings.TrimSpace(data.FirstLine)
	event.SecondLine = strings.TrimSpace(data.SecondLine)
	event.Region = strings.TrimSpace(data.Region)
	event.City = strings.TrimSpace(data.City)
	event.PostalCode = strings.TrimSpace(data.PostalCode)
	event.Description = strings.TrimSpace(data.Description)
	event.AddressStatus = strings.ToLower(strings.TrimSpace(data.Status))
	event.PaymentMethodID = prefixedID(data.ID, "paymtd_")
	event.PaymentMethodType = strings.ToLower(strings.TrimSpace(data.Type))
	event.PaymentMethodOrigin = strings.TrimSpace(data.Origin)
	event.SavedAt = parseTime(data.SavedAt)
	if data.Card != nil {
		event.CardBrand = strings.ToLower(strings.TrimSpace(data.Card.Type))
		event.CardLast4 = strings.TrimSpace(data.Card.Last4)
		event.CardExpiryMonth = data.Card.ExpiryMonth
		event.CardExpiryYear = data.Card.ExpiryYear
	}
	if data.Paypal != nil {
		event.PaypalEmail = strings.TrimSpace(data.Paypal.Email)
	}
	return event, nil
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}

func prefixedID(id, prefix string) string {
	if strings.HasPrefix(id, prefix) {
		return id
	}
	return ""
}

func priceID(items []paddleItem) string {
	if len(items) > 0 {
		return items[0].Price.ID
	}
	return ""
}

func parseTime(raw string) time.Time {
	if raw == "" {
		return time.Time{}
	}
	parsed, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		return time.Time{}
	}
	return parsed
}

// parseAmount converts a decimal amount string to minor units exactly.
// An absent amount is zero; a present but malformed amount is an error.
func parseAmount(raw string) (int64, error) {
	if raw == "" {
		return 0, nil
	}
	whole, frac, _ := strings.Cut(raw, ".")
	if whole == "" && frac == "" {
		return 0, fmt.Errorf("services: invalid payment amount %q", raw)
	}
	if len(frac) > 2 || strings.Contains(frac, ".") {
		return 0, fmt.Errorf("services: invalid payment amount %q", raw)
	}
	for _, digit := range whole + frac {
		if digit < '0' || digit > '9' {
			return 0, fmt.Errorf("services: invalid payment amount %q", raw)
		}
	}
	if whole == "" {
		whole = "0"
	}
	major, err := strconv.ParseInt(whole, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("services: invalid payment amount %q", raw)
	}
	var minor int64
	if frac != "" {
		minor = int64(frac[0]-'0') * 10
		if len(frac) == 2 {
			minor += int64(frac[1] - '0')
		}
	}
	if major > (math.MaxInt64-minor)/100 {
		return 0, fmt.Errorf("services: invalid payment amount %q", raw)
	}
	return major*100 + minor, nil
}

var validTransitions = map[string][]string{
	"":         {"trialing", "active", "paused", "past_due", "canceled"},
	"trialing": {"trialing", "active", "canceled", "past_due", "paused"},
	"active":   {"active", "canceled", "past_due", "paused"},
	"paused":   {"paused", "active", "canceled", "past_due"},
	"past_due": {"past_due", "active", "canceled", "paused"},
	"canceled": {"canceled", "active", "trialing"},
}

func validTransition(from, to string) bool {
	return slices.Contains(validTransitions[from], to)
}

func isSubscriptionEvent(eventType string) bool {
	return strings.HasPrefix(eventType, "subscription.") || eventType == eventUserCancel
}

func retryDelayFor(reason string, attempts int) time.Duration {
	if isOrphanReason(reason) {
		return orphanDelay(attempts)
	}
	return retryDelay(attempts)
}

func orphanDelay(attempts int) time.Duration {
	const (
		base = 30 * time.Second
		max  = 30 * time.Minute
	)
	delay := base
	for i := 1; i < attempts && delay < max; i++ {
		delay *= 2
	}
	if delay > max {
		return max
	}
	return delay
}

func retryDelay(attempts int) time.Duration {
	const (
		base = 5 * time.Second
		max  = 60 * time.Second
	)
	delay := base
	for i := 1; i < attempts && delay < max; i++ {
		delay *= 2
	}
	if delay > max {
		return max
	}
	return delay
}
