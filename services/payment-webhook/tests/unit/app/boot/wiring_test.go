package boot_test

import (
	"net/http"
	"testing"
	"time"

	"github.com/kunalPisolkar24/detectAI/services/payment-webhook/internal/app/boot"
	"github.com/kunalPisolkar24/detectAI/services/payment-webhook/internal/config"
	"github.com/kunalPisolkar24/detectAI/services/payment-webhook/internal/platform/observability"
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
}

func TestBootObservabilityWithoutEndpoint(t *testing.T) {
	obs, logger, err := boot.BootObservability(config.Config{}, "dev")
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := obs.(observability.NullTelemetry); !ok {
		t.Fatalf("telemetry = %T; want NullTelemetry", obs)
	}
	if logger == nil {
		t.Fatal("logger = nil, want the plain stdout logger on the null boot")
	}
}

func TestNewPublisherReportsConfigFailure(t *testing.T) {
	t.Setenv("AWS_SHARED_CREDENTIALS_FILE", t.TempDir())

	_, err := boot.NewPublisher(config.Config{
		QueueURL:      "https://sqs.us-east-1.amazonaws.com/123456789012/events",
		PublishBudget: time.Second,
	})
	if err == nil {
		t.Fatal("invalid AWS credentials plane did not fail publisher boot")
	}
}

func TestNewPublisher(t *testing.T) {
	t.Setenv("AWS_REGION", "us-east-1")
	t.Setenv("AWS_ACCESS_KEY_ID", "test")
	t.Setenv("AWS_SECRET_ACCESS_KEY", "test")
	t.Setenv("AWS_EC2_METADATA_DISABLED", "true")

	cfg := config.Config{
		QueueURL:      "https://sqs.us-east-1.amazonaws.com/123456789012/events",
		PublishBudget: 3 * time.Second,
	}
	service, err := boot.NewPublisher(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if service == nil {
		t.Fatal("nil publisher")
	}
	if got := service.Budget(); got != cfg.PublishBudget {
		t.Fatalf("budget = %v; want %v", got, cfg.PublishBudget)
	}
}
