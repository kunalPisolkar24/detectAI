package boot_test

import (
	"bytes"
	"context"
	"errors"
	"log"
	"net"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/kunalPisolkar24/detectAI/services/payment-webhook/internal/app/boot"
	"github.com/kunalPisolkar24/detectAI/services/payment-webhook/internal/platform/observability"
)

type deadlineTelemetry struct {
	observability.NullTelemetry
	remaining chan time.Duration
}

func (t deadlineTelemetry) Shutdown(ctx context.Context) error {
	deadline, ok := ctx.Deadline()
	if !ok {
		t.remaining <- 0
		return nil
	}
	t.remaining <- time.Until(deadline)
	return nil
}

type failingTelemetry struct {
	observability.NullTelemetry
}

func (failingTelemetry) Shutdown(context.Context) error {
	return errors.New("boom")
}

func TestRunRejectsInvalidDeploymentFlick(t *testing.T) {
	t.Setenv("ENV_TYPE", "invalid")

	err := boot.Run()
	if err == nil || !strings.Contains(err.Error(), "boot: deployment flick:") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestRunRejectsInvalidConfig(t *testing.T) {
	t.Setenv("ENV_TYPE", "dev")
	t.Setenv("PORT", "not-a-port")

	err := boot.Run()
	if err == nil || !strings.Contains(err.Error(), "boot: load config:") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestRunReportsServerFailure(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()

	t.Setenv("ENV_TYPE", "dev")
	t.Setenv("PORT", strconv.Itoa(listener.Addr().(*net.TCPAddr).Port))
	t.Setenv("PADDLE_WEBHOOK_SECRET", "boot-test-webhook-secret")
	t.Setenv("QUEUE_URL", "https://sqs.us-east-1.amazonaws.com/123456789012/events")
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
	t.Setenv("AWS_REGION", "us-east-1")
	t.Setenv("AWS_ACCESS_KEY_ID", "test")
	t.Setenv("AWS_SECRET_ACCESS_KEY", "test")
	t.Setenv("AWS_EC2_METADATA_DISABLED", "true")

	err = boot.Run()
	if err == nil || !strings.Contains(err.Error(), "server exited:") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestShutdownObservabilityBoundsDrain(t *testing.T) {
	telemetry := deadlineTelemetry{remaining: make(chan time.Duration, 1)}

	boot.ShutdownObservability(telemetry)

	remaining := <-telemetry.remaining
	if remaining <= 0 || remaining > 15*time.Second {
		t.Fatalf("shutdown budget = %v; want about 15s", remaining)
	}
}

func TestShutdownObservabilityLogsFailure(t *testing.T) {
	original := log.Writer()
	var output bytes.Buffer
	log.SetOutput(&output)
	t.Cleanup(func() { log.SetOutput(original) })

	boot.ShutdownObservability(failingTelemetry{})

	if !strings.Contains(output.String(), "observability drain incomplete: boom") {
		t.Fatalf("unexpected log output: %q", output.String())
	}
}
