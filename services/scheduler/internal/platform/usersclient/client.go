// Package usersclient posts the scheduler's job requests to the users service.
package usersclient

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/kunalPisolkar24/detectAI/services/scheduler/internal/platform/observability"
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

func errorCodeOf(raw []byte) string {
	var payload struct {
		Code string `json:"code"`
	}
	if err := json.Unmarshal(raw, &payload); err == nil && payload.Code != "" {
		return payload.Code
	}
	return "error"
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
		return nil, fmt.Errorf("users: %s returned %s: %s", path, response.Status, bytes.TrimSpace(detail))
	}
	return raw, nil
}
