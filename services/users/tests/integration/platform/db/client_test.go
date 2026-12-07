package db_test

import (
	"context"
	"testing"
	"time"

	"github.com/kunalPisolkar24/detectAI/services/users/internal/platform/db"
	"github.com/kunalPisolkar24/detectAI/services/users/tests/integration/support"
)

func TestMain(m *testing.M) {
	support.Main(m)
}

func TestConnectPingDisconnect(t *testing.T) {
	fixture := support.Postgres(t)

	ctx := context.Background()
	client, err := db.Connect(ctx, fixture.DSN, nil)
	if err != nil {
		t.Fatalf("Connect: %v", err)
	}
	if err := client.Ping(ctx); err != nil {
		t.Fatalf("Ping: %v", err)
	}
	if err := client.Disconnect(ctx); err != nil {
		t.Fatalf("Disconnect: %v", err)
	}
}

func TestMigrationsApplied(t *testing.T) {
	fixture := support.Postgres(t)
	ctx := context.Background()

	var usersExists bool
	err := fixture.Pool.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM information_schema.tables WHERE table_name = 'users')").Scan(&usersExists)
	if err != nil {
		t.Fatalf("probe users table: %v", err)
	}
	if !usersExists {
		t.Fatal("users table missing; init migrations did not run")
	}

	var consumeExists bool
	err = fixture.Pool.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM pg_proc WHERE proname = 'usage_consume')").Scan(&consumeExists)
	if err != nil {
		t.Fatalf("probe usage_consume: %v", err)
	}
	if !consumeExists {
		t.Fatal("usage_consume function missing; init migrations did not run")
	}
}

func TestDisconnectHonoursContextWhileConnCheckedOut(t *testing.T) {
	fixture := support.Postgres(t)
	ctx := context.Background()

	client, err := db.Connect(ctx, fixture.DSN, nil)
	if err != nil {
		t.Fatalf("Connect: %v", err)
	}
	conn, err := client.Pool().Acquire(ctx)
	if err != nil {
		t.Fatalf("Acquire: %v", err)
	}
	defer conn.Release()

	shortCtx, cancel := context.WithTimeout(ctx, 50*time.Millisecond)
	defer cancel()
	if err := client.Disconnect(shortCtx); err == nil {
		t.Fatal("Disconnect with checked-out conn and short ctx succeeded, want ctx error")
	}
}

func TestConnectClosedPortFails(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if _, err := db.Connect(ctx, "postgres://users:password@127.0.0.1:1/users_db?sslmode=disable", nil); err == nil {
		t.Fatal("Connect to closed port succeeded, want ping error")
	}
}
