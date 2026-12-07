package config_test

import (
	"strings"
	"testing"

	"github.com/kunalPisolkar24/detectAI/services/users/internal/config"
)

func TestObservabilityUnsetByDefault(t *testing.T) {
	cfg, err := config.Resolve(baseSource())
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	if cfg.OTelEndpoint != "" || cfg.NewRelicKey != "" {
		t.Fatalf("expected telemetry disabled, got endpoint=%q key-set=%v", cfg.OTelEndpoint, cfg.NewRelicKey != "")
	}
}

func TestObservabilityGate(t *testing.T) {
	t.Run("endpoint without license fails", func(t *testing.T) {
		source := baseSource()
		source["OTEL_EXPORTER_OTLP_ENDPOINT"] = "https://otlp.eu01.nr-data.net"
		if _, err := config.Resolve(source); err == nil || !strings.Contains(err.Error(), "NEW_RELIC_LICENSE_KEY") {
			t.Fatalf("Resolve error = %v, want NEW_RELIC_LICENSE_KEY error", err)
		}
	})

	t.Run("endpoint with short license fails", func(t *testing.T) {
		source := baseSource()
		source["OTEL_EXPORTER_OTLP_ENDPOINT"] = "https://otlp.eu01.nr-data.net"
		source["NEW_RELIC_LICENSE_KEY"] = "short"
		if _, err := config.Resolve(source); err == nil || !strings.Contains(err.Error(), "NEW_RELIC_LICENSE_KEY") {
			t.Fatalf("Resolve error = %v, want NEW_RELIC_LICENSE_KEY error", err)
		}
	})

	t.Run("endpoint with license resolves", func(t *testing.T) {
		source := baseSource()
		source["OTEL_EXPORTER_OTLP_ENDPOINT"] = "https://otlp.eu01.nr-data.net"
		source["NEW_RELIC_LICENSE_KEY"] = "local-dev-newrelic-license-key"
		source["OTEL_SERVICE_NAME"] = "users"
		source["OTEL_SERVICE_VERSION"] = "abc123"
		source["OTEL_TRACE_SAMPLE_RATIO"] = "0.5"

		cfg, err := config.Resolve(source)
		if err != nil {
			t.Fatalf("Resolve: %v", err)
		}
		if cfg.OTelEndpoint == "" || cfg.NewRelicKey == "" || cfg.OTelName != "users" || cfg.OTelVersion != "abc123" || cfg.OTelSampleRatio != 0.5 {
			t.Fatalf("unexpected observability config: %+v", cfg)
		}
	})

	for _, raw := range []string{"0", "1.5", "NaN", "abc"} {
		t.Run("invalid sample ratio "+raw, func(t *testing.T) {
			source := baseSource()
			source["OTEL_TRACE_SAMPLE_RATIO"] = raw
			if _, err := config.Resolve(source); err == nil || !strings.Contains(err.Error(), "OTEL_TRACE_SAMPLE_RATIO") {
				t.Fatalf("Resolve error = %v, want OTEL_TRACE_SAMPLE_RATIO error", err)
			}
		})
	}
}
