package payments

import (
	"encoding/json"
	"fmt"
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
	PriceID              string
	Email                string
	CurrencyCode         string
	SubtotalMinor        int64
	DiscountMinor        int64
	TaxMinor             int64
	TotalMinor           int64
	CurrentPeriodEnd     time.Time
	ScheduledAction      string
	ScheduledEffectiveAt time.Time
	CanceledAt           time.Time
	BilledAt             time.Time
	UserID               string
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
		Status               string       `json:"status"`
		Email                string       `json:"email"`
		CurrencyCode         string       `json:"currency_code"`
		Subtotal             string       `json:"subtotal"`
		Discount             string       `json:"discount"`
		Tax                  string       `json:"tax"`
		Total                string       `json:"total"`
		UserID               string       `json:"userId"`
		PaddleSubscriptionID string       `json:"paddleSubscriptionId"`
		Items                []paddleItem `json:"items"`
		CurrentBillingPeriod struct {
			EndsAt string `json:"ends_at"`
		} `json:"current_billing_period"`
		ScheduledChange struct {
			Action      string `json:"action"`
			EffectiveAt string `json:"effective_at"`
		} `json:"scheduled_change"`
		CustomData struct {
			UserID    string `json:"user_id"`
			UserIDAlt string `json:"userId"`
		} `json:"custom_data"`
		CanceledAt string `json:"canceled_at"`
		BilledAt   string `json:"billed_at"`
	} `json:"data"`
}

func parsePaddleEvent(payload []byte) (paddleEvent, error) {
	var raw paddlePayload
	if err := json.Unmarshal(payload, &raw); err != nil {
		return paddleEvent{}, fmt.Errorf("services: parse payment event: %w", err)
	}
	data := raw.Data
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
		SubtotalMinor:   parseAmount(data.Subtotal),
		DiscountMinor:   parseAmount(data.Discount),
		TaxMinor:        parseAmount(data.Tax),
		TotalMinor:      parseAmount(data.Total),
		UserID:          firstNonEmpty(data.CustomData.UserID, data.CustomData.UserIDAlt, data.UserID),
		ScheduledAction: strings.ToLower(strings.TrimSpace(data.ScheduledChange.Action)),
	}
	event.SubscriptionID = firstNonEmpty(data.SubscriptionID, prefixedID(data.ID, "sub_"), data.PaddleSubscriptionID)
	event.CurrentPeriodEnd = parseTime(data.CurrentBillingPeriod.EndsAt)
	if event.ScheduledAction != "" {
		event.ScheduledEffectiveAt = parseTime(data.ScheduledChange.EffectiveAt)
		if event.CurrentPeriodEnd.IsZero() {
			event.CurrentPeriodEnd = event.ScheduledEffectiveAt
		}
	}
	event.CanceledAt = parseTime(data.CanceledAt)
	event.BilledAt = parseTime(data.BilledAt)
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

func parseAmount(raw string) int64 {
	if raw == "" {
		return 0
	}
	value, err := strconv.ParseFloat(raw, 64)
	if err != nil {
		return 0
	}
	return int64(value * 100)
}

var validTransitions = map[string][]string{
	"":         {"trialing", "active"},
	"trialing": {"trialing", "active", "canceled", "past_due"},
	"active":   {"active", "canceled", "past_due", "paused"},
	"paused":   {"paused", "active", "canceled"},
	"past_due": {"past_due", "active", "canceled"},
	"canceled": {"canceled", "active", "trialing"},
}

func validTransition(from, to string) bool {
	return slices.Contains(validTransitions[from], to)
}

func isSubscriptionEvent(eventType string) bool {
	return strings.HasPrefix(eventType, "subscription.") || eventType == eventUserCancel
}

func staleEvent(occurredAt, lastOccurredAt time.Time, lastStatus, newStatus string) bool {
	if lastOccurredAt.IsZero() || occurredAt.IsZero() {
		return false
	}
	if lastOccurredAt.After(occurredAt) {
		return true
	}
	return lastOccurredAt.Equal(occurredAt) && lastStatus == newStatus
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
