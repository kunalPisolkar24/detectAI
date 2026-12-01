package outputs_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/outputs"
)

const terraformJSON = `{
  "queue_urls": {
    "sensitive": false,
    "type": ["map", "string"],
    "value": {"payment_events.fifo": "http://localhost:9324/queue"}
  },
  "cache_endpoint_urls": {
    "sensitive": false,
    "type": ["map", "string"],
    "value": {"detectai-dev-cache": "redis://localhost:6379"}
  }
}`

func TestTerraformLookupUnwrapsValue(t *testing.T) {
	runner := &recordingRunner{stdout: terraformJSON}
	provider := &outputs.Terraform{Manifest: testCatalog(), Runner: runner}

	value, found, err := provider.Lookup(context.Background(), "aws", "infra", "queue_urls", "payment_events.fifo")
	if err != nil {
		t.Fatal(err)
	}
	if !found || value != "http://localhost:9324/queue" {
		t.Fatalf("lookup = %q, %t", value, found)
	}
	assertCalls(t, runner.calls, []string{"terraform -chdir=infra/terraform output -json"})
}

func TestTerraformCachesPerStack(t *testing.T) {
	runner := &recordingRunner{stdout: terraformJSON}
	provider := &outputs.Terraform{Manifest: testCatalog(), Runner: runner}
	ctx := context.Background()

	for _, item := range []string{"payment_events.fifo", "missing"} {
		if _, _, err := provider.Lookup(ctx, "aws", "infra", "queue_urls", item); err != nil {
			t.Fatal(err)
		}
	}
	if _, _, err := provider.Lookup(ctx, "aws", "other", "queue_urls", "payment_events.fifo"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := provider.Lookup(ctx, "aws", "infra", "cache_endpoint_urls", "detectai-dev-cache"); err != nil {
		t.Fatal(err)
	}
	assertCalls(t, runner.calls, []string{
		"terraform -chdir=infra/terraform output -json",
		"terraform -chdir=other/terraform output -json",
	})
}

func TestTerraformMissingOutputAndItem(t *testing.T) {
	runner := &recordingRunner{stdout: terraformJSON}
	provider := &outputs.Terraform{Manifest: testCatalog(), Runner: runner}

	for _, tc := range []struct {
		name   string
		output string
		item   string
	}{
		{"unknown output", "atlas_connection_uris", "detectai-dev-mongo"},
		{"unknown item", "queue_urls", "missing"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, found, err := provider.Lookup(context.Background(), "aws", "infra", tc.output, tc.item)
			if err != nil {
				t.Fatal(err)
			}
			if found {
				t.Error("lookup should not be found")
			}
		})
	}
}

func TestTerraformLookupErrors(t *testing.T) {
	want := errors.New("boom")
	for _, tc := range []struct {
		name   string
		stack  string
		runner *recordingRunner
		want   string
	}{
		{"unknown stack", "missing", &recordingRunner{stdout: terraformJSON}, "is not in the catalog"},
		{"no terraform root", "web", &recordingRunner{stdout: terraformJSON}, "has no terraform root"},
		{"runner error", "infra", &recordingRunner{err: want}, "read outputs for infra"},
		{"non-zero exit", "infra", &recordingRunner{stdout: terraformJSON, stderr: "no state", exit: 1}, "terraform exited 1"},
		{"bad json", "infra", &recordingRunner{stdout: "not json"}, "decode outputs for infra"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			provider := &outputs.Terraform{Manifest: testCatalog(), Runner: tc.runner}
			_, _, err := provider.Lookup(context.Background(), "aws", tc.stack, "queue_urls", "payment_events.fifo")
			if err == nil {
				t.Fatal("expected an error")
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Errorf("err = %q, want it to contain %q", err, tc.want)
			}
			if tc.name == "runner error" && !errors.Is(err, want) {
				t.Errorf("err = %v, want %v", err, want)
			}
		})
	}
}
