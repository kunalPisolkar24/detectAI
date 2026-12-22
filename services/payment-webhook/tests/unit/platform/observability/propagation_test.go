package observability_test

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/hex"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	logsv1 "go.opentelemetry.io/proto/otlp/collector/logs/v1"
	tracev1 "go.opentelemetry.io/proto/otlp/collector/trace/v1"
	"google.golang.org/protobuf/proto"

	"github.com/kunalPisolkar24/detectAI/services/payment-webhook/internal/platform/observability"
	otelobs "github.com/kunalPisolkar24/detectAI/services/payment-webhook/internal/platform/observability/otel"
)

const (
	inboundTraceID = "4bf92f3577b34da6a3ce929d0e0e4736"
	inboundSpanID  = "00f067aa0ba902b7"
)

func TestTheWiredBootJoinsTheInboundTrace(t *testing.T) {
	receiver := newOTLPReceiver(t)
	tel, _, err := otelobs.Boot(otelConfig(resolvePlane(t, map[string]string{
		"OTEL_EXPORTER_OTLP_ENDPOINT": receiver.endpoint,
		"NEW_RELIC_LICENSE_KEY":       "unit-test-license-key-16",
	})), "prod")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tel.Shutdown(context.Background()) })

	engine := gin.New()
	observability.Wire(tel, engine)
	engine.GET("/v1/check", func(c *gin.Context) { c.Status(http.StatusOK) })

	req := httptest.NewRequest(http.MethodGet, "/v1/check", nil)
	req.Header.Set("traceparent", "00-"+inboundTraceID+"-"+inboundSpanID+"-01")
	engine.ServeHTTP(httptest.NewRecorder(), req)

	flush(t, tel)

	ids := spanTraceIDs(t, receiver.payloads("/v1/traces"))
	if len(ids) == 0 {
		t.Fatal("the receiver saw no span; the route must be traced")
	}
	if !contains(ids, inboundTraceID) {
		t.Errorf("no span joined the inbound trace %s; the exported trace ids were %v", inboundTraceID, ids)
	}
}

func TestTheLogRecordCarriesTheRequestTrace(t *testing.T) {
	receiver := newOTLPReceiver(t)
	tel, logger, err := otelobs.Boot(otelConfig(resolvePlane(t, map[string]string{
		"OTEL_EXPORTER_OTLP_ENDPOINT": receiver.endpoint,
		"NEW_RELIC_LICENSE_KEY":       "unit-test-license-key-16",
	})), "prod")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tel.Shutdown(context.Background()) })

	engine := gin.New()
	observability.Wire(tel, engine)
	engine.GET("/v1/check", func(c *gin.Context) {
		observability.FromContext(c.Request.Context(), logger).Info("the record must carry the request trace")
		c.Status(http.StatusOK)
	})

	req := httptest.NewRequest(http.MethodGet, "/v1/check", nil)
	req.Header.Set("traceparent", "00-"+inboundTraceID+"-"+inboundSpanID+"-01")
	engine.ServeHTTP(httptest.NewRecorder(), req)

	flush(t, tel)

	ids := logTraceIDs(t, receiver.payloads("/v1/logs"))
	if len(ids) == 0 {
		t.Fatal("the receiver saw no log record; the tee must carry the zap record")
	}
	if !contains(ids, inboundTraceID) {
		t.Errorf("no log record carried the request trace %s; the exported trace ids were %v", inboundTraceID, ids)
	}
}

func flush(t *testing.T, tel observability.Telemetry) {
	t.Helper()
	drain, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := tel.Shutdown(drain); err != nil {
		t.Fatalf("Shutdown: %v", err)
	}
}

func spanTraceIDs(t *testing.T, payloads [][]byte) []string {
	t.Helper()
	var ids []string
	for _, payload := range payloads {
		export := &tracev1.ExportTraceServiceRequest{}
		if proto.Unmarshal(unwrapGzip(t, payload), export) != nil {
			continue
		}
		for _, resourceSpans := range export.ResourceSpans {
			for _, scopeSpans := range resourceSpans.ScopeSpans {
				for _, span := range scopeSpans.Spans {
					ids = append(ids, hex.EncodeToString(span.TraceId))
				}
			}
		}
	}
	return ids
}

func logTraceIDs(t *testing.T, payloads [][]byte) []string {
	t.Helper()
	var ids []string
	for _, payload := range payloads {
		export := &logsv1.ExportLogsServiceRequest{}
		if proto.Unmarshal(unwrapGzip(t, payload), export) != nil {
			continue
		}
		for _, resourceLogs := range export.ResourceLogs {
			for _, scopeLogs := range resourceLogs.ScopeLogs {
				for _, record := range scopeLogs.LogRecords {
					ids = append(ids, hex.EncodeToString(record.TraceId))
				}
			}
		}
	}
	return ids
}

func unwrapGzip(t *testing.T, payload []byte) []byte {
	t.Helper()
	var gunzip *gzip.Reader
	var err error
	if gunzip, err = gzip.NewReader(bytes.NewReader(payload)); err != nil {
		return payload
	}
	defer gunzip.Close()
	plain, err := io.ReadAll(gunzip)
	if err != nil {
		t.Fatalf("unwrapping the gzipped payload: %v", err)
	}
	return plain
}

func contains(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}
