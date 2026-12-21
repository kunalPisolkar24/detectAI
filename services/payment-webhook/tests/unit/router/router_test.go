package router_test

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

	"github.com/kunalPisolkar24/detectAI/services/payment-webhook/internal/config"
	"github.com/kunalPisolkar24/detectAI/services/payment-webhook/internal/platform/observability"
	"github.com/kunalPisolkar24/detectAI/services/payment-webhook/internal/platform/queue"
	"github.com/kunalPisolkar24/detectAI/services/payment-webhook/internal/router"
)

const paddleSecret = "change-me-min-16-chars"

// The engine mounts a fake queue; router tests never touch SQS.
type fakeQueue struct {
	mu        sync.Mutex
	published []queue.Message
	err       error
}

func (f *fakeQueue) Publish(_ context.Context, message queue.Message) error {
	if f.err != nil {
		return f.err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.published = append(f.published, message)
	return nil
}

func newEngine(t *testing.T, target queue.Queue) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)
	return router.New(router.Dependencies{
		Config: config.Config{
			PaddleSecret: paddleSecret,
			MaxBodyBytes: 1 << 20,
		},
		Publisher: queue.NewService(target, 1500*time.Millisecond),
		Telemetry: observability.NullTelemetry{},
		Logger:    zap.NewNop(),
	})
}

func TestPaddleFacePublishesASignedBody(t *testing.T) {
	target := &fakeQueue{}
	ts := strconv.FormatInt(time.Now().Unix(), 10)
	body := []byte(`{"event_id":"evt_router","event_type":"subscription.updated","occurred_at":"2026-11-02T07:40:26.540606Z","data":{"id":"sub_1"}}`)
	mac := hmac.New(sha256.New, []byte(paddleSecret))
	mac.Write([]byte(ts + ":"))
	mac.Write(body)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/webhook/paddle", strings.NewReader(string(body)))
	req.Header.Set("Paddle-Signature", "ts="+ts+";h1="+hex.EncodeToString(mac.Sum(nil)))
	w := httptest.NewRecorder()
	newEngine(t, target).ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", w.Code)
	}
	if body := w.Body.String(); body != `{"status":"queued"}` {
		t.Errorf("body = %q, want the queued envelope", body)
	}
	if len(target.published) != 1 {
		t.Fatalf("published = %d, want one message through the mounted service", len(target.published))
	}
	if target.published[0].Source != queue.SourcePaddle {
		t.Errorf("Source = %q, want %q", target.published[0].Source, queue.SourcePaddle)
	}
}

func TestInternalFaceIsRetired(t *testing.T) {
	target := &fakeQueue{}
	req := httptest.NewRequest(http.MethodPost, "/api/v1/internal/events", nil)
	req.Header.Set("x-api-key", paddleSecret)
	w := httptest.NewRecorder()
	newEngine(t, target).ServeHTTP(w, req)
	if w.Code != http.StatusNotFound {
		t.Errorf("status = %d, want the framework's 404", w.Code)
	}
	if len(target.published) != 0 {
		t.Errorf("the retired face published %d messages", len(target.published))
	}
}

func TestProbesMoveUnderTheAPIv1Prefix(t *testing.T) {
	engine := newEngine(t, &fakeQueue{})
	paths := map[string]string{
		"/api/v1/health": `{"status":"ok"}`,
		"/api/v1/ready":  `{"status":"ready"}`,
	}
	for path, want := range paths {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		w := httptest.NewRecorder()
		engine.ServeHTTP(w, req)
		if w.Code != http.StatusOK {
			t.Errorf("GET %s = %d, want 200", path, w.Code)
		}
		if got := w.Body.String(); got != want {
			t.Errorf("GET %s body = %q, want %q", path, got, want)
		}
	}
	for _, path := range []string{"/health", "/ready"} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		w := httptest.NewRecorder()
		engine.ServeHTTP(w, req)
		if w.Code != http.StatusNotFound {
			t.Errorf("GET %s = %d, want the framework's 404", path, w.Code)
		}
	}
}

func TestReaderBoundClampsToTheSQSCeiling(t *testing.T) {
	target := &fakeQueue{}
	req := httptest.NewRequest(http.MethodPost, "/api/v1/webhook/paddle",
		strings.NewReader(strings.Repeat("x", 262145)))
	w := httptest.NewRecorder()
	newEngine(t, target).ServeHTTP(w, req)
	if w.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("status = %d, want 413", w.Code)
	}
	if body := w.Body.String(); body != `{"error":"request body exceeds 262144 bytes"}` {
		t.Errorf("body = %q, want the SQS ceiling named", body)
	}
	if len(target.published) != 0 {
		t.Errorf("an unshippable body reached the queue %d times", len(target.published))
	}
}

func TestPaddleFaceRequiresAValidSignature(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/api/v1/webhook/paddle", nil)
	w := httptest.NewRecorder()
	newEngine(t, &fakeQueue{}).ServeHTTP(w, req)
	if w.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want 401 from the signature guard, not a framework default", w.Code)
	}
	if body := w.Body.String(); body != `{"error":"unauthorized"}` {
		t.Errorf("body = %q, want the generic unauthorized envelope", body)
	}
	if header := w.Header().Get("WWW-Authenticate"); header != "" {
		t.Errorf("WWW-Authenticate = %q, want absent", header)
	}
}

// TestConcurrentSignedDeliveries drives one engine from many goroutines so
// `make test-race` exercises the shared handler, verifier, and queue path.
func TestConcurrentSignedDeliveries(t *testing.T) {
	target := &fakeQueue{}
	engine := newEngine(t, target)
	body := []byte(`{"event_id":"evt_router","event_type":"subscription.updated","occurred_at":"2026-11-02T07:40:26.540606Z","notification_id":"ntf_1","data":{"id":"sub_1"}}`)

	const deliveries = 32
	var wg sync.WaitGroup
	codes := make(chan int, deliveries)
	for range deliveries {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ts := strconv.FormatInt(time.Now().Unix(), 10)
			mac := hmac.New(sha256.New, []byte(paddleSecret))
			mac.Write([]byte(ts + ":"))
			mac.Write(body)
			req := httptest.NewRequest(http.MethodPost, "/api/v1/webhook/paddle", strings.NewReader(string(body)))
			req.Header.Set("Paddle-Signature", "ts="+ts+";h1="+hex.EncodeToString(mac.Sum(nil)))
			w := httptest.NewRecorder()
			engine.ServeHTTP(w, req)
			codes <- w.Code
		}()
	}
	wg.Wait()
	close(codes)
	for code := range codes {
		if code != http.StatusOK {
			t.Errorf("concurrent status = %d, want 200", code)
		}
	}
	target.mu.Lock()
	defer target.mu.Unlock()
	if len(target.published) != deliveries {
		t.Errorf("published = %d, want %d", len(target.published), deliveries)
	}
}
