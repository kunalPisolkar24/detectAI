package observability_test

import (
	"bytes"
	"compress/gzip"
	"context"
	otelobs "github.com/kunalPisolkar24/detectAI/services/workers/internal/platform/observability/otel"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	tracev1 "go.opentelemetry.io/proto/otlp/collector/trace/v1"
	commonv1 "go.opentelemetry.io/proto/otlp/common/v1"
	"google.golang.org/protobuf/proto"

	"github.com/kunalPisolkar24/detectAI/services/workers/internal/config"
	"github.com/kunalPisolkar24/detectAI/services/workers/internal/platform/observability"
)

type otlpReceiver struct {
	endpoint string
	mu       sync.Mutex
	hits     map[string]int
	bodies   map[string][][]byte
}

func newOTLPReceiver(t *testing.T) *otlpReceiver {
	t.Helper()
	receiver := &otlpReceiver{hits: map[string]int{}, bodies: map[string][][]byte{}}
	mux := http.NewServeMux()
	for _, path := range []string{"/v1/traces", "/v1/metrics", "/v1/logs"} {
		mux.HandleFunc(path, receiver.collect)
	}
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	receiver.endpoint = server.URL
	return receiver
}

func (r *otlpReceiver) collect(w http.ResponseWriter, req *http.Request) {
	body, err := io.ReadAll(req.Body)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	r.mu.Lock()
	r.hits[req.URL.Path]++
	r.bodies[req.URL.Path] = append(r.bodies[req.URL.Path], body)
	r.mu.Unlock()
	w.WriteHeader(http.StatusOK)
}

type source map[string]string

func (s source) Get(key string) (string, bool) {
	value, ok := s[key]
	return value, ok
}

func resolvePlane(extra map[string]string) config.Config {
	values := source{
		"USERS_BASE_URL":     "http://localhost:8090",
		"USERS_API_KEY":      "local-dev-api-key-16-chars",
		"PAYMENTS_QUEUE_URL": "http://localhost:9324/000000000000/payment_events.fifo",
	}
	for key, value := range extra {
		values[key] = value
	}
	cfg, err := config.Resolve(values)
	if err != nil {
		panic(err)
	}
	return cfg
}

func otelConfig(cfg config.Config) otelobs.Config {
	return otelobs.Config{
		Endpoint:       cfg.OTelEndpoint,
		LicenseKey:     cfg.NewRelicKey,
		ServiceName:    cfg.OTelName,
		ServiceVersion: cfg.OTelVersion,
		SampleRatio:    cfg.OTelSampleRatio,
	}
}

func TestNullBootLeavesTheEngineUntouched(t *testing.T) {
	tel, err := otelobs.Boot(otelConfig(resolvePlane(nil)), "dev")
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := tel.(observability.NullTelemetry); !ok {
		t.Fatalf("Boot = %T, want NullTelemetry", tel)
	}
	engine := gin.New()
	before := len(engine.Handlers)
	observability.Wire(tel, engine)
	if len(engine.Handlers) != before {
		t.Fatal("the null boot must not install middleware")
	}
	ctx, end := tel.TrackJob(context.Background(), "session-cleanup")
	if ctx == nil || end == nil {
		t.Fatal("TrackJob returned nils")
	}
	end()
	tel.RecordJob("session-cleanup", observability.JobSuccess, time.Millisecond)
	tel.RecordFailure("session-cleanup", "api_call")
	tel.RecordDownstream("IngestEvent", observability.DownstreamOK, time.Millisecond)
	if err := tel.Flush(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := tel.Shutdown(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func TestWiredBootPushesAllSignals(t *testing.T) {
	receiver := newOTLPReceiver(t)
	cfg := resolvePlane(map[string]string{
		"OTEL_EXPORTER_OTLP_ENDPOINT": receiver.endpoint,
		"NEW_RELIC_LICENSE_KEY":       "unit-test-license-key-16",
		"OTEL_SERVICE_NAME":           "workers-test",
		"OTEL_SERVICE_VERSION":        "1.2.3",
		"OTEL_TRACE_SAMPLE_RATIO":     "1",
	})
	tel, err := otelobs.Boot(otelConfig(cfg), "prod")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tel.Shutdown(context.Background()) })
	if _, ok := tel.(*otelobs.TelemetryService); !ok {
		t.Fatalf("Boot = %T, want the wired service", tel)
	}

	engine := gin.New()
	before := len(engine.Handlers)
	observability.Wire(tel, engine)
	if len(engine.Handlers) <= before {
		t.Fatal("the wired boot must install otelgin middleware")
	}
	engine.GET("/check", func(c *gin.Context) { c.Status(http.StatusOK) })
	res := httptest.NewRecorder()
	engine.ServeHTTP(res, httptest.NewRequest(http.MethodGet, "/check", nil))
	if res.Code != http.StatusOK {
		t.Fatalf("route status = %d", res.Code)
	}

	ctx, end := tel.TrackJob(context.Background(), "payment-sweep")
	if ctx == nil || end == nil {
		t.Fatal("TrackJob returned nils")
	}
	end()
	tel.RecordJob("payment-sweep", observability.JobError, 12*time.Millisecond)
	tel.RecordFailure("payment-sweep", "api_call")
	tel.RecordDownstream("IngestEvent", observability.DownstreamOK, time.Millisecond)
	slog.Info("the tee must carry this record to OTLP and stdout")
	slog.Default().With("job", "payment-sweep").WithGroup("result").Info("structured record")

	drain, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := tel.Flush(drain); err != nil {
		t.Fatalf("Flush: %v", err)
	}
	for _, path := range []string{"/v1/traces", "/v1/metrics", "/v1/logs"} {
		if receiver.hits[path] == 0 {
			t.Errorf("the receiver never saw %s", path)
		}
	}
	attrs := resourceAttributes(t, receiver.bodies["/v1/traces"])
	for key, want := range map[string]string{
		"service.name":                "workers-test",
		"service.version":             "1.2.3",
		"deployment.environment":      "prod",
		"deployment.environment.name": "prod",
	} {
		if attrs[key] != want {
			t.Errorf("resource %s = %q, want %q", key, attrs[key], want)
		}
	}
}

func TestWiredBootFallsBackToDefaults(t *testing.T) {
	receiver := newOTLPReceiver(t)
	cfg := resolvePlane(map[string]string{
		"OTEL_EXPORTER_OTLP_ENDPOINT": receiver.endpoint,
		"NEW_RELIC_LICENSE_KEY":       "unit-test-license-key-16",
	})
	tel, err := otelobs.Boot(otelConfig(cfg), "dev")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tel.Shutdown(context.Background()) })
	_, end := tel.TrackJob(context.Background(), "payment-batch")
	end()
	drain, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := tel.Shutdown(drain); err != nil {
		t.Fatal(err)
	}
	attrs := resourceAttributes(t, receiver.bodies["/v1/traces"])
	if attrs["service.name"] != "workers" || attrs["service.version"] != "dev" ||
		attrs["deployment.environment"] != "dev" {
		t.Fatalf("unexpected fallback attributes: %v", attrs)
	}
}

func resourceAttributes(t *testing.T, payloads [][]byte) map[string]string {
	t.Helper()
	for _, payload := range payloads {
		raw := payload
		if gunzip, err := gzip.NewReader(bytes.NewReader(raw)); err == nil {
			decompressed, err := io.ReadAll(gunzip)
			_ = gunzip.Close()
			if err == nil {
				raw = decompressed
			}
		}
		export := &tracev1.ExportTraceServiceRequest{}
		if proto.Unmarshal(raw, export) != nil {
			continue
		}
		for _, spans := range export.ResourceSpans {
			if spans.Resource == nil {
				continue
			}
			attrs := map[string]string{}
			for _, attr := range spans.Resource.Attributes {
				if typed, ok := attr.Value.Value.(*commonv1.AnyValue_StringValue); ok {
					attrs[attr.Key] = typed.StringValue
				}
			}
			return attrs
		}
	}
	t.Fatal("no decodable resource payload")
	return nil
}
