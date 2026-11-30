package values_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/manifest"
)

func writeFile(t *testing.T, dir, name, content string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func fixture(name string) string {
	return filepath.Join("testdata", name)
}

func ruleStack() manifest.Stack {
	return manifest.Stack{
		Name: "svc",
		Slug: "svc",
		Rules: []manifest.Rule{
			{Kind: "min_length", Params: map[string]any{"key": "API_KEY", "value": 16}},
			{Kind: "required_with", Params: map[string]any{
				"trigger": "OTEL_EXPORTER_OTLP_ENDPOINT", "key": "LICENSE_KEY", "min_length": 16,
			}},
			{Kind: "url", Params: map[string]any{
				"key": "OTEL_EXPORTER_OTLP_ENDPOINT", "schemes": []any{"http", "https"},
			}},
		},
	}
}
