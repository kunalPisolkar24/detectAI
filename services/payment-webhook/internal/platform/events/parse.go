// Package events parses Paddle bodies once so envelope and message shaping
// cannot disagree about ids.
package events

import (
	"encoding/json"
	"strings"
)

// ParseEvent reads event metadata in one pass; a malformed body yields an unknown-typed Event.
func ParseEvent(body []byte) Event {
	var p payload
	if err := json.Unmarshal(body, &p); err != nil {
		return Event{Type: UnknownEventType}
	}
	data := p.Data
	return Event{
		ID:            p.EventID,
		Type:          eventType(p.EventType),
		Sub:           subscriptionID(data),
		Customer:      customerID(data),
		TransactionID: transactionID(data),
		OccurredAt:    p.OccurredAt,
		UserID:        userID(data),
	}
}

func eventType(raw string) string {
	if strings.TrimSpace(raw) == "" {
		return UnknownEventType
	}
	return raw
}

// subscriptionID reads the explicit field first, then a sub_-prefixed data.id — a bare id must not group wrongly.
func subscriptionID(data payloadData) string {
	if data.SubscriptionID != "" {
		return data.SubscriptionID
	}
	if strings.HasPrefix(data.ID, subscriptionIDPrefix) {
		return data.ID
	}
	return ""
}

func customerID(data payloadData) string {
	if data.CustomerID != "" {
		return data.CustomerID
	}
	if strings.HasPrefix(data.ID, customerIDPrefix) {
		return data.ID
	}
	return ""
}

func transactionID(data payloadData) string {
	if data.TransactionID != "" {
		return data.TransactionID
	}
	if strings.HasPrefix(data.ID, transactionIDPrefix) {
		return data.ID
	}
	return ""
}

func userID(data payloadData) string {
	text, ok := data.CustomData[customDataUserID].(string)
	if !ok {
		return ""
	}
	return text
}
