package boot_test

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/kunalPisolkar24/detectAI/services/chats/internal/app/boot"
	"github.com/kunalPisolkar24/detectAI/services/chats/internal/config"
	"github.com/kunalPisolkar24/detectAI/services/chats/internal/platform/observability"
)

func TestNewHTTPServer(t *testing.T) {
	handler := http.NewServeMux()
	srv := boot.NewHTTPServer(config.Config{Port: 8090}, handler)

	if srv.Addr != ":8090" {
		t.Fatalf("Addr = %q; want %q", srv.Addr, ":8090")
	}
	if srv.Handler != handler {
		t.Fatal("Handler was not retained")
	}
	if !srv.Protocols.HTTP1() || !srv.Protocols.UnencryptedHTTP2() || srv.Protocols.HTTP2() {
		t.Fatalf("unexpected protocols: %s", srv.Protocols)
	}
}

func TestBootObservabilityWithoutEndpoint(t *testing.T) {
	lifecycle := boot.NewLifecycle()
	obs, err := boot.BootObservability(config.Config{}, "dev", lifecycle)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := obs.(observability.NullTelemetry); !ok {
		t.Fatalf("telemetry = %T; want NullTelemetry", obs)
	}
	lifecycle.Drain()
}

func TestConnectCacheReportsBadEndpoint(t *testing.T) {
	lifecycle := boot.NewLifecycle()
	plane, err := boot.ConnectCache(config.Config{RedisEndpoint: "not-a-url"}, lifecycle)

	if err == nil || !strings.Contains(err.Error(), "boot: connect redis:") {
		t.Fatalf("unexpected error: %v", err)
	}
	if plane.Entries != nil || plane.Locker != nil || plane.Limiter != nil {
		t.Fatalf("plane = %+v, want zero plane on error", plane)
	}
	lifecycle.Drain()
}

func TestConnectDatabaseReportsFailure(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	lifecycle := boot.NewLifecycle()

	_, err := boot.ConnectDatabase(ctx, config.Config{MongoURI: "mongodb://127.0.0.1:1", MongoDatabase: "test"}, lifecycle)
	if err == nil || !strings.Contains(err.Error(), "boot: connect mongo:") {
		t.Fatalf("unexpected error: %v", err)
	}
	lifecycle.Drain()
}

func TestNewDependenciesReportsDatabaseFailure(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	lifecycle := boot.NewLifecycle()

	_, err := boot.NewDependencies(ctx, config.Config{MongoURI: "mongodb://127.0.0.1:1", MongoDatabase: "test"}, "dev", lifecycle)
	if err == nil || !strings.Contains(err.Error(), "boot: connect mongo:") {
		t.Fatalf("unexpected error: %v", err)
	}
	lifecycle.Drain()
}
