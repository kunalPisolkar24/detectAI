package setup_test

import (
	"context"
	"testing"
	"time"

	"github.com/kunalPisolkar24/detectAI/services/users/internal/platform/cache/limiter"
	"github.com/kunalPisolkar24/detectAI/services/users/internal/platform/cache/lock"
	"github.com/kunalPisolkar24/detectAI/services/users/internal/platform/cache/setup"
	"github.com/kunalPisolkar24/detectAI/services/users/internal/platform/cache/store"
)

func TestNewFallsBackToNullPlaneWhenRedisUnreachable(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	plane, disconnect := setup.New(ctx, "redis://127.0.0.1:1")
	defer func() { _ = disconnect(context.Background()) }()

	if _, ok := plane.Store.(store.Null); !ok {
		t.Fatalf("store = %T, want store.Null", plane.Store)
	}
	if _, ok := plane.Locker.(lock.Null); !ok {
		t.Fatalf("locker = %T, want lock.Null", plane.Locker)
	}
	if _, ok := plane.Limiter.(limiter.Null); !ok {
		t.Fatalf("limiter = %T, want limiter.Null", plane.Limiter)
	}
}
