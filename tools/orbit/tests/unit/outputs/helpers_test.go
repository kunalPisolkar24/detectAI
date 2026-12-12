package outputs_test

import (
	"context"
	"strings"
	"testing"

	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/manifest"
)

func testCatalog() *manifest.Manifest {
	return &manifest.Manifest{
		Project: "detectai",
		Planes: map[string]manifest.PlaneConfig{
			"dev":   {},
			"floci": {Endpoint: "http://localhost:4566"},
			"aws":   {},
		},
		Defaults: manifest.Defaults{Region: "ap-southeast-2"},
		Stacks: []manifest.Stack{
			{Name: "infra", Slug: "infra", TerraformRoot: "infra/terraform"},
			{Name: "other", Slug: "other", TerraformRoot: "other/terraform"},
			{Name: "web"},
		},
	}
}

type fakeProvider struct {
	value string
	found bool
	err   error
	calls []string
}

func (f *fakeProvider) Lookup(_ context.Context, plane, account, stack, output, item string) (string, bool, error) {
	f.calls = append(f.calls, strings.Join([]string{plane, account, stack, output, item}, "/"))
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
