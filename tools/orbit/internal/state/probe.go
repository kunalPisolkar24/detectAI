package state

import (
	"context"
	"fmt"
	"net/http"
	"time"
)

func Probe(ctx context.Context, endpoint string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint+"/", nil)
	if err != nil {
		return fmt.Errorf("probe emulator at %s: %w", endpoint, err)
	}
	client := &http.Client{Timeout: 2 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("check that the emulator is reachable at %s (e.g. docker start floci): %w", endpoint, err)
	}
	defer resp.Body.Close()
	return nil
}
