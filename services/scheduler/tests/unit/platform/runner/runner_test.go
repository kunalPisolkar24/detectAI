package runner_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/kunalPisolkar24/detectAI/services/scheduler/internal/jobs"
	"github.com/kunalPisolkar24/detectAI/services/scheduler/internal/platform/observability"
	"github.com/kunalPisolkar24/detectAI/services/scheduler/internal/platform/runner"
	"github.com/kunalPisolkar24/detectAI/services/scheduler/internal/platform/usersclient"
)

type fakeTelemetry struct {
	tracked   int32
	recorded  int32
	failures  int32
	lastJob   string
	lastState observability.JobStatus
}

func (f *fakeTelemetry) TrackJob(ctx context.Context, job string) (context.Context, func()) {
	atomic.AddInt32(&f.tracked, 1)
	return ctx, func() {}
}

func (f *fakeTelemetry) RecordJob(job string, status observability.JobStatus, _ time.Duration) {
	atomic.AddInt32(&f.recorded, 1)
	f.lastJob, f.lastState = job, status
}

func (f *fakeTelemetry) RecordFailure(string, observability.FailureReason) {
	atomic.AddInt32(&f.failures, 1)
}
func (f *fakeTelemetry) RecordDownstream(string, observability.DownstreamCode, time.Duration) {}
func (f *fakeTelemetry) Flush(context.Context) error                                          { return nil }
func (f *fakeTelemetry) Shutdown(context.Context) error {
	return nil
}

var _ observability.Telemetry = (*fakeTelemetry)(nil)

func captureLogs(t *testing.T) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&buf, nil)))
	t.Cleanup(func() { slog.SetDefault(prev) })
	return &buf
}

func newRunner(url string, obs observability.Telemetry) *runner.Runner {
	params := jobs.Parameters{
		SweepEnvironment:          "sandbox",
		SessionCleanupBatchLimit:  1000,
		PaymentSweepBatchLimit:    1000,
		PaymentEventsCleanupLimit: 1000,
		PaymentEventsOlderThan:    168 * time.Hour,
		PaymentBatchLimit:         100,
		PaymentBatchLease:         120 * time.Second,
	}
	return runner.New(runner.Dependencies{
		Client: usersclient.New(usersclient.Dependencies{
			BaseURL:   url,
			APIKey:    "local-dev-api-key-16-chars",
			Telemetry: observability.NullTelemetry{},
		}),
		Registry:     jobs.NewRegistry(),
		Params:       params,
		Telemetry:    obs,
		JobTimeout:   time.Second,
		BatchTimeout: 20 * time.Millisecond,
	})
}

func TestRunnerSuccessAndTelemetry(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `{"deleted":2}`)
	}))
	defer server.Close()
	logs := captureLogs(t)
	obs := &fakeTelemetry{}
	run := newRunner(server.URL, obs)
	if names := run.Names(); len(names) != 4 {
		t.Fatalf("unexpected registered names: %v", names)
	}
	result, err := run.Run(context.Background(), jobs.SessionCleanupName)
	if err != nil {
		t.Fatal(err)
	}
	if result.Deleted != 2 || obs.tracked != 1 || obs.recorded != 1 || obs.failures != 0 {
		t.Fatalf("unexpected run: %+v / %+v", result, obs)
	}
	for _, want := range []string{`"msg":"job completed"`, `"job":"session-cleanup"`, `"status":"success"`, `"deleted":2`} {
		if !strings.Contains(logs.String(), want) {
			t.Fatalf("completion log missing %s: %s", want, logs.String())
		}
	}
	if obs.lastJob != jobs.SessionCleanupName || obs.lastState != observability.JobSuccess {
		t.Fatalf("unexpected telemetry labels: %s %s", obs.lastJob, obs.lastState)
	}
}

func TestRunnerUnknownJob(t *testing.T) {
	var calls int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&calls, 1)
	}))
	defer server.Close()
	obs := &fakeTelemetry{}
	_, err := newRunner(server.URL, obs).Run(context.Background(), "unknown")
	if err == nil || calls != 0 || obs.recorded != 0 {
		t.Fatalf("unknown job must fail before any call: %v / calls=%d", err, calls)
	}
}

func TestRunnerRecordsFailure(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
	}))
	defer server.Close()
	logs := captureLogs(t)
	obs := &fakeTelemetry{}
	if _, err := newRunner(server.URL, obs).Run(context.Background(), jobs.PaymentSweepName); err == nil {
		t.Fatal("expected a failure")
	}
	if obs.failures != 1 || obs.lastState != observability.JobError {
		t.Fatalf("unexpected telemetry: %+v", obs)
	}
	for _, want := range []string{`"msg":"job failed"`, `"level":"ERROR"`, `"job":"payment-sweep"`, `"status":"error"`} {
		if !strings.Contains(logs.String(), want) {
			t.Fatalf("failure log missing %s: %s", want, logs.String())
		}
	}
}

func TestRunnerTimeouts(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-time.After(2 * time.Second):
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()
	run := newRunner(server.URL, &fakeTelemetry{})
	if got := run.Timeout(jobs.PaymentBatchName); got != 20*time.Millisecond {
		t.Fatalf("batch timeout: %v", got)
	}
	if got := run.Timeout(jobs.SessionCleanupName); got != time.Second {
		t.Fatalf("job timeout: %v", got)
	}
	for _, name := range []string{jobs.SessionCleanupName, jobs.PaymentBatchName} {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		_, err := run.Run(ctx, name)
		cancel()
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("%s: expected deadline exceeded, got %v", name, err)
		}
	}
}
