package usersclient_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/kunalPisolkar24/detectAI/services/scheduler/internal/platform/usersclient"
)

func TestPostSendsConnectHeadersAndBody(t *testing.T) {
	var seen map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/users.v1.PaymentService/Sweep" {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
		if got := r.Header.Get("x-api-key"); got != "local-dev-api-key-16-chars" {
			t.Errorf("unexpected API key header: %q", got)
		}
		if got := r.Header.Get("Connect-Protocol-Version"); got != "1" {
			t.Errorf("unexpected protocol header: %q", got)
		}
		if got := r.Header.Get("Content-Type"); got != "application/json" {
			t.Errorf("unexpected content type: %q", got)
		}
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Error(err)
		}
		if err := json.Unmarshal(body, &seen); err != nil {
			t.Error(err)
		}
		_, _ = io.WriteString(w, `{"canceled":3}`)
	}))
	defer server.Close()

	client := usersclient.New(server.URL, "local-dev-api-key-16-chars")
	raw, err := client.Post(context.Background(), "/users.v1.PaymentService/Sweep", map[string]any{"batchLimit": 10})
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != `{"canceled":3}` || seen["batchLimit"] != float64(10) {
		t.Fatalf("unexpected exchange: %s / %v", raw, seen)
	}
}

func TestPostReportsNonSuccessWithoutSecrets(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = io.WriteString(w, "denied")
	}))
	defer server.Close()

	client := usersclient.New(server.URL, "super-secret-key-value")
	_, err := client.Post(context.Background(), "/users.v1.UserService/Cleanup", struct{}{})
	if err == nil {
		t.Fatal("expected an error")
	}
	if !strings.Contains(err.Error(), "401") || strings.Contains(err.Error(), "super-secret-key-value") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestPostRejectsOversizedResponse(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, strings.Repeat("x", 1<<20+1))
	}))
	defer server.Close()

	client := usersclient.New(server.URL, "local-dev-api-key-16-chars")
	if _, err := client.Post(context.Background(), "/job", struct{}{}); err == nil || !strings.Contains(err.Error(), "exceeds") {
		t.Fatalf("expected a size error: %v", err)
	}
}

func TestPostHonoursCancellation(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-time.After(2 * time.Second):
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	client := usersclient.New(server.URL, "local-dev-api-key-16-chars")
	if _, err := client.Post(ctx, "/job", struct{}{}); err == nil {
		t.Fatal("expected a cancellation error")
	}
}

func TestPostReportsMalformedURL(t *testing.T) {
	client := usersclient.New("http://[::1", "local-dev-api-key-16-chars")
	if _, err := client.Post(context.Background(), "/job", struct{}{}); err == nil {
		t.Fatal("expected a URL error")
	}
}

func TestPostReportsMarshalFailure(t *testing.T) {
	client := usersclient.New("http://localhost:8090", "local-dev-api-key-16-chars")
	if _, err := client.Post(context.Background(), "/job", make(chan int)); err == nil {
		t.Fatal("an unmarshalable body must fail")
	}
}

func TestPostReportsReadFailure(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hijacker, ok := w.(http.Hijacker)
		if !ok {
			t.Error("the test server must support hijacking")
			return
		}
		conn, _, err := hijacker.Hijack()
		if err != nil {
			t.Error(err)
			return
		}
		_ = conn.Close()
	}))
	defer server.Close()

	client := usersclient.New(server.URL, "local-dev-api-key-16-chars")
	if _, err := client.Post(context.Background(), "/job", struct{}{}); err == nil {
		t.Fatal("a dropped response must fail")
	}
}
