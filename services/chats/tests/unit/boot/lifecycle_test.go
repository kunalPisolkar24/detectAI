package boot_test

import (
	"bytes"
	"context"
	"errors"
	"log"
	"strings"
	"testing"
	"time"

	"github.com/kunalPisolkar24/detectAI/services/chats/internal/app/boot"
)

func TestLifecycleDrainInRegistrationOrder(t *testing.T) {
	lifecycle := boot.NewLifecycle()
	var order []string
	lifecycle.Add("telemetry", 15*time.Second, func(ctx context.Context) error {
		order = append(order, "telemetry")
		deadline, ok := ctx.Deadline()
		if !ok {
			t.Error("telemetry closer received no deadline")
		} else if remaining := time.Until(deadline); remaining > 15*time.Second || remaining < 14*time.Second {
			t.Errorf("telemetry budget = %v; want about 15s", remaining)
		}
		return nil
	})
	lifecycle.Add("mongo", 5*time.Second, func(ctx context.Context) error {
		order = append(order, "mongo")
		deadline, ok := ctx.Deadline()
		if !ok {
			t.Error("mongo closer received no deadline")
		} else if remaining := time.Until(deadline); remaining > 5*time.Second {
			t.Errorf("mongo budget = %v; want at most 5s", remaining)
		}
		return nil
	})

	lifecycle.Drain()

	if got := strings.Join(order, ","); got != "telemetry,mongo" {
		t.Fatalf("drain order = %q; want %q", got, "telemetry,mongo")
	}
}

func TestLifecycleDrainLogsFailureAndContinues(t *testing.T) {
	original := log.Writer()
	var output bytes.Buffer
	log.SetOutput(&output)
	t.Cleanup(func() { log.SetOutput(original) })

	lifecycle := boot.NewLifecycle()
	called := false
	lifecycle.Add("observability drain incomplete", time.Second, func(context.Context) error {
		return errors.New("boom")
	})
	lifecycle.Add("redis disconnect", time.Second, func(context.Context) error {
		called = true
		return nil
	})

	lifecycle.Drain()

	if !called {
		t.Fatal("a failing closer blocked the next one")
	}
	if !strings.Contains(output.String(), "observability drain incomplete: boom") {
		t.Fatalf("unexpected log output: %q", output.String())
	}
}
