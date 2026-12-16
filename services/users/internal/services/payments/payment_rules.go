package payments

import (
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	paymentmodels "github.com/kunalPisolkar24/detectAI/services/users/internal/models/payments"
)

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
	for _, payment := range data.Payments {
		parsed := paddlePayment{
			PaymentMethodID: strings.TrimSpace(payment.PaymentMethodID),
			Status:          strings.ToLower(strings.TrimSpace(payment.Status)),
			Type:            strings.ToLower(strings.TrimSpace(payment.MethodDetails.Type)),
			CreatedAt:       parseTime(payment.CreatedAt),
		}
		if payment.MethodDetails.Card != nil {
			parsed.CardBrand = strings.ToLower(strings.TrimSpace(payment.MethodDetails.Card.Type))
			parsed.CardLast4 = strings.TrimSpace(payment.MethodDetails.Card.Last4)
			parsed.CardExpiryMonth = payment.MethodDetails.Card.ExpiryMonth
			parsed.CardExpiryYear = payment.MethodDetails.Card.ExpiryYear
		}
		if payment.MethodDetails.Paypal != nil {
			parsed.PaypalEmail = firstNonEmpty(
				strings.TrimSpace(payment.MethodDetails.Paypal.Email),
				strings.TrimSpace(payment.MethodDetails.Paypal.PayerEmail),
			)
		}
		event.Payments = append(event.Payments, parsed)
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
	"":                                       {paymentmodels.SubscriptionStatusTrialing, paymentmodels.SubscriptionStatusActive, paymentmodels.SubscriptionStatusPaused, paymentmodels.SubscriptionStatusPastDue, paymentmodels.SubscriptionStatusCanceled},
	paymentmodels.SubscriptionStatusTrialing: {paymentmodels.SubscriptionStatusTrialing, paymentmodels.SubscriptionStatusActive, paymentmodels.SubscriptionStatusCanceled, paymentmodels.SubscriptionStatusPastDue, paymentmodels.SubscriptionStatusPaused},
	paymentmodels.SubscriptionStatusActive:   {paymentmodels.SubscriptionStatusActive, paymentmodels.SubscriptionStatusCanceled, paymentmodels.SubscriptionStatusPastDue, paymentmodels.SubscriptionStatusPaused},
	paymentmodels.SubscriptionStatusPaused:   {paymentmodels.SubscriptionStatusPaused, paymentmodels.SubscriptionStatusActive, paymentmodels.SubscriptionStatusCanceled, paymentmodels.SubscriptionStatusPastDue},
	paymentmodels.SubscriptionStatusPastDue:  {paymentmodels.SubscriptionStatusPastDue, paymentmodels.SubscriptionStatusActive, paymentmodels.SubscriptionStatusCanceled, paymentmodels.SubscriptionStatusPaused},
	paymentmodels.SubscriptionStatusCanceled: {paymentmodels.SubscriptionStatusCanceled, paymentmodels.SubscriptionStatusActive, paymentmodels.SubscriptionStatusTrialing},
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
