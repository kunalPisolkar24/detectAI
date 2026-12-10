package state

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"
)

var ErrEmulatorUnreachable = errors.New("emulator unreachable")

type emulatorError struct {
	endpoint string
	cause    error
}

func (e *emulatorError) Error() string {
	return "emulator unreachable at " + e.endpoint + " (docker start floci)"
}

func (e *emulatorError) Unwrap() error { return e.cause }

func (e *emulatorError) Is(target error) bool { return target == ErrEmulatorUnreachable }

func emulatorUnreachable(endpoint string, cause error) error {
	return &emulatorError{endpoint: endpoint, cause: cause}
}

func Probe(ctx context.Context, endpoint string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint+"/", nil)
	if err != nil {
		return fmt.Errorf("invalid emulator endpoint %s: %w", endpoint, err)
	}
	client := &http.Client{Timeout: 2 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return emulatorUnreachable(endpoint, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 500 {
		return emulatorUnreachable(endpoint, fmt.Errorf("unexpected HTTP status %s from endpoint", resp.Status))
	}
	return nil
}
