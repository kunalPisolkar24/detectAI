package outputs_test

import (
	"context"
	"strings"
	"testing"

	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/driver"
	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/manifest"
)

func testCatalog() *manifest.Manifest {
	return &manifest.Manifest{
		Planes: map[string]manifest.PlaneConfig{
			"dev": {Outputs: map[string]map[string]string{
				"queue_urls": {"payment_events.fifo": "http://localhost:9324/queue"},
			}},
		},
		Stacks: []manifest.Stack{
			{Name: "infra", TerraformRoot: "infra/terraform"},
			{Name: "other", TerraformRoot: "other/terraform"},
			{Name: "web"},
		},
	}
}

type recordingRunner struct {
	calls  []string
	stdout string
	stderr string
	exit   int
	err    error
}

func (r *recordingRunner) Run(_ context.Context, name string, args []string, _ map[string]string) (driver.Result, error) {
	r.calls = append(r.calls, strings.Join(append([]string{name}, args...), " "))
	if r.err != nil {
		return driver.Result{}, r.err
	}
	return driver.Result{Stdout: r.stdout, Stderr: r.stderr, ExitCode: r.exit}, nil
}

type fakeProvider struct {
	value string
	found bool
	err   error
	calls []string
}

func (f *fakeProvider) Lookup(_ context.Context, plane, stack, output, item string) (string, bool, error) {
	f.calls = append(f.calls, strings.Join([]string{plane, stack, output, item}, "/"))
	return f.value, f.found, f.err
}

func assertCalls(t *testing.T, got, want []string) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("calls = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("call[%d] = %q, want %q", i, got[i], want[i])
		}
	}
}
