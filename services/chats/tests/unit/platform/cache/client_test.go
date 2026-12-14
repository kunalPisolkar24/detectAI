package cache_test

import (
	"context"
	"testing"
	"time"

	driver "github.com/redis/go-redis/v9"

	"github.com/kunalPisolkar24/detectAI/services/chats/internal/platform/cache/client"
)

func TestNewSelectsStandaloneClientForRedisScheme(t *testing.T) {
	conn, err := client.New("redis://127.0.0.1:6379")
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer func() { _ = conn.Disconnect(context.Background()) }()

	if _, ok := conn.Raw().(*driver.Client); !ok {
		t.Fatalf("Raw() = %T, want *driver.Client for a redis:// endpoint", conn.Raw())
	}
}

func TestNewSelectsClusterClientForRedissScheme(t *testing.T) {
	conn, err := client.New("rediss://127.0.0.1:6379")
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer func() { _ = conn.Disconnect(context.Background()) }()

	if _, ok := conn.Raw().(*driver.ClusterClient); !ok {
		t.Fatalf("Raw() = %T, want *driver.ClusterClient for a rediss:// endpoint", conn.Raw())
	}
}

func TestConnectFailsLoudOnUnreachableRediss(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	conn, err := client.Connect(ctx, "rediss://127.0.0.1:1")
	if err == nil {
		_ = conn.Disconnect(context.Background())
		t.Fatal("Connect = nil error, want a failure against a closed port")
	}
}
