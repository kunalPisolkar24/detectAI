// Package usersclient posts Connect JSON requests to the users service.
package usersclient

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/kunalPisolkar24/detectAI/services/workers/internal/platform/observability"
)

const (
	apiKeyHeader      = "x-api-key"
	protocolHeader    = "Connect-Protocol-Version"
	maxResponseBytes  = 1 << 20
	maxErrorBodyBytes = 256
)

// Client is the single outbound seam; it carries the shared credential and
// reuses connections across invocations.
type Client struct {
	baseURL   string
	apiKey    string
	http      *http.Client
	telemetry observability.Telemetry
}

// New builds the client from the resolved config plane.
func New(baseURL, apiKey string, telemetry observability.Telemetry) *Client {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.MaxIdleConnsPerHost = 4
	return &Client{
		baseURL:   baseURL,
		apiKey:    apiKey,
		http:      &http.Client{Transport: transport},
		telemetry: telemetry,
	}
}

func procedureOf(path string) string {
	if index := strings.LastIndex(path, "/"); index >= 0 {
		return path[index+1:]
	}
	return path
}

// ErrInvalidArgument marks a users rejection of the request itself: the
// same request will be rejected on every retry.
var ErrInvalidArgument = errors.New("users: invalid argument")

// Error is a non-2xx users response carrying its Connect code.
type Error struct {
	Path       string
	Status     string
	StatusCode int
	Code       string
	Detail     string
}

func (e *Error) Error() string {
	return fmt.Sprintf("users: %s returned %s [%s]: %s", e.Path, e.Status, e.Code, e.Detail)
}

func (e *Error) Is(target error) bool {
	return target == ErrInvalidArgument && e.Code == "invalid_argument"
}

func errorCodeOf(raw []byte) string {
	var payload struct {
		Code string `json:"code"`
	}
	if err := json.Unmarshal(raw, &payload); err == nil && payload.Code != "" {
		return payload.Code
	}
	return "error"
}

const ingestEventPath = "/users.v1.PaymentWorkerService/IngestEvent"

// IngestRequest is the users PaymentWorkerService.IngestEvent wire shape;
// OccurredAt is an RFC3339 timestamp and Payload marshals as base64.
type IngestRequest struct {
	EventID        string `json:"eventId"`
	Environment    string `json:"environment"`
	EventType      string `json:"eventType"`
	OccurredAt     string `json:"occurredAt"`
	NotificationID string `json:"notificationId,omitempty"`
	Source         string `json:"source,omitempty"`
	UserID         string `json:"userId,omitempty"`
	CustomerID     string `json:"customerId,omitempty"`
	SubscriptionID string `json:"subscriptionId,omitempty"`
	TransactionID  string `json:"transactionId,omitempty"`
	Payload        []byte `json:"payload"`
}

// IngestEvent stores one payment event in users; inserted is false for a duplicate.
func (c *Client) IngestEvent(ctx context.Context, request IngestRequest) (bool, error) {
	raw, err := c.Post(ctx, ingestEventPath, request)
	if err != nil {
		return false, err
	}
	var response struct {
		Inserted bool `json:"inserted"`
	}
	if err := json.Unmarshal(raw, &response); err != nil {
		return false, fmt.Errorf("users: decode %s response: %w", ingestEventPath, err)
	}
	return response.Inserted, nil
}

// Post sends one Connect-protocol JSON request and returns the response body.
func (c *Client) Post(ctx context.Context, path string, body any) ([]byte, error) {
	started := time.Now()
	code := "ok"
	defer func() {
		if c.telemetry != nil {
			c.telemetry.RecordDownstream(procedureOf(path), code, time.Since(started))
		}
	}()

	payload, err := json.Marshal(body)
	if err != nil {
		code = "internal"
		return nil, fmt.Errorf("users: encode %s request: %w", path, err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+path, bytes.NewReader(payload))
	if err != nil {
		code = "internal"
		return nil, fmt.Errorf("users: build %s request: %w", path, err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set(protocolHeader, "1")
	req.Header.Set(apiKeyHeader, c.apiKey)

	response, err := c.http.Do(req)
	if err != nil {
		code = "unavailable"
		return nil, fmt.Errorf("users: %s: %w", path, err)
	}
	defer response.Body.Close()

	raw, err := io.ReadAll(io.LimitReader(response.Body, maxResponseBytes+1))
	if err != nil {
		code = "unavailable"
		return nil, fmt.Errorf("users: read %s response: %w", path, err)
	}
	if len(raw) > maxResponseBytes {
		code = "internal"
		return nil, fmt.Errorf("users: %s response exceeds %d bytes", path, maxResponseBytes)
	}
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		code = errorCodeOf(raw)
		detail := raw
		if len(detail) > maxErrorBodyBytes {
			detail = detail[:maxErrorBodyBytes]
		}
		return nil, &Error{
			Path:       path,
			Status:     response.Status,
			StatusCode: response.StatusCode,
			Code:       code,
			Detail:     string(bytes.TrimSpace(detail)),
		}
	}
	return raw, nil
}
