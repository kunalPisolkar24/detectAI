// Package payments consumes payment events and ingests them into users.
package payments

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/kunalPisolkar24/detectAI/services/workers/internal/consumers/contracts"
	"github.com/kunalPisolkar24/detectAI/services/workers/internal/platform/usersclient"
)

// payloadEnvelope is the fallback id/timestamp source when SQS attributes are absent.
type payloadEnvelope struct {
	EventID    string `json:"event_id"`
	EventType  string `json:"event_type"`
	OccurredAt string `json:"occurred_at"`
}

// mapMessage builds the ingest request; attributes win over the body envelope.
func mapMessage(msg contracts.Message, environment string) (usersclient.IngestRequest, error) {
	if len(msg.Body) == 0 {
		return usersclient.IngestRequest{}, fmt.Errorf("payments: empty message body")
	}
	envelope := payloadEnvelope{}
	_ = json.Unmarshal(msg.Body, &envelope)

	attr := func(key string) string { return strings.TrimSpace(msg.Attributes[key]) }
	eventID := firstNonEmpty(attr("event_id"), envelope.EventID)
	eventType := firstNonEmpty(attr("event_type"), envelope.EventType)
	if eventID == "" {
		return usersclient.IngestRequest{}, fmt.Errorf("payments: missing event_id")
	}
	if eventType == "" {
		return usersclient.IngestRequest{}, fmt.Errorf("payments: missing event_type")
	}
	occurredRaw := firstNonEmpty(attr("occurred_at"), envelope.OccurredAt)
	occurred, err := parseOccurred(occurredRaw)
	if err != nil {
		return usersclient.IngestRequest{}, fmt.Errorf("payments: %w", err)
	}

	userID := attr("user_id")
	if userID != "" {
		if _, err := uuid.Parse(userID); err != nil {
			slog.Warn("payments: omitting non-uuid user_id attribute", "event_id", eventID)
			userID = ""
		}
	}

	return usersclient.IngestRequest{
		EventID:        eventID,
		Environment:    environment,
		EventType:      eventType,
		OccurredAt:     occurred.Format(time.RFC3339Nano),
		Source:         attr("source"),
		UserID:         userID,
		CustomerID:     attr("customer_id"),
		SubscriptionID: attr("subscription_id"),
		TransactionID:  attr("transaction_id"),
		Payload:        msg.Body,
	}, nil
}

func parseOccurred(raw string) (time.Time, error) {
	if raw == "" {
		return time.Time{}, fmt.Errorf("missing occurred_at")
	}
	parsed, err := time.Parse(time.RFC3339Nano, raw)
	if err != nil {
		return time.Time{}, fmt.Errorf("invalid occurred_at %q", raw)
	}
	return parsed, nil
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}
