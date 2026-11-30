package inject_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/manifest"
)

func loadManifest(t *testing.T, content string) *manifest.Manifest {
	t.Helper()
	path := filepath.Join(t.TempDir(), "orbit.yaml")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	m, err := manifest.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func decodeJSON(t *testing.T, raw string) map[string]any {
	t.Helper()
	var value map[string]any
	if err := json.Unmarshal([]byte(raw), &value); err != nil {
		t.Fatalf("not a JSON object: %q (%v)", raw, err)
	}
	return value
}
