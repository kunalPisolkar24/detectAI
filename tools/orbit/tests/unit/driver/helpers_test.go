package driver_test

import (
	"context"
	"testing"

	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/driver"
)

type call struct {
	name string
	args []string
	env  map[string]string
}

type fakeRunner struct {
	calls   []call
	results []driver.Result
}

func (f *fakeRunner) Run(_ context.Context, name string, args []string, env map[string]string) (driver.Result, error) {
	f.calls = append(f.calls, call{name: name, args: args, env: env})
	if len(f.results) == 0 {
		return driver.Result{}, nil
	}
	result := f.results[0]
	f.results = f.results[1:]
	return result, nil
}

type fakeStreamingRunner struct {
	calls  []call
	lines  []string
	result driver.Result
}

func (f *fakeStreamingRunner) Run(_ context.Context, name string, args []string, env map[string]string) (driver.Result, error) {
	f.calls = append(f.calls, call{name: name, args: args, env: env})
	return f.result, nil
}

func (f *fakeStreamingRunner) RunStreaming(_ context.Context, name string, args []string, env map[string]string, onLine driver.OutputFunc) (driver.Result, error) {
	f.calls = append(f.calls, call{name: name, args: args, env: env})
	for _, line := range f.lines {
		onLine(line)
	}
	return f.result, nil
}

func assertArgs(t *testing.T, got, want []string) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("args = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("arg[%d] = %q, want %q (args = %v)", i, got[i], want[i], got)
		}
	}
}

func testBackend() driver.Backend {
	return driver.Backend{Bucket: "state-bucket", Key: "svc/terraform.tfstate", Region: "ap-southeast-2"}
}

func testOptions() driver.Options {
	return driver.Options{Backend: testBackend()}
}
