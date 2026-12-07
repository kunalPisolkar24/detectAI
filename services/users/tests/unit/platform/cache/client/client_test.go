package client_test

import (
	"context"
	"testing"
	"time"

	"github.com/kunalPisolkar24/detectAI/services/users/internal/platform/cache/client"
)

func TestConnectRejectsBadEndpoint(t *testing.T) {
	if _, err := client.Connect(context.Background(), "://bad"); err == nil {
		t.Fatal("Connect(bad url) succeeded, want error")
	}
}

func TestConnectClosedPortFails(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if _, err := client.Connect(ctx, "redis://127.0.0.1:1"); err == nil {
		t.Fatal("Connect(closed port) succeeded, want error")
	}
}
