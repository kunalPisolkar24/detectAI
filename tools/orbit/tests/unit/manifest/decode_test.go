package manifest_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/manifest"
)

func TestLoadValidFixture(t *testing.T) {
	m := loadOrFatal(t, fixture("valid.yaml"))
	if m.Version != 1 {
		t.Errorf("version = %d, want 1", m.Version)
	}
	if len(m.Stacks) != 3 {
		t.Fatalf("stacks = %d, want 3", len(m.Stacks))
	}
	if got := m.Planes["dev"].Outputs["queue_urls"]["payment_events.fifo"]; got == "" {
		t.Error("dev plane output missing")
	}
	var service manifest.Stack
	for _, stack := range m.Stacks {
		if stack.Name == "document-parser" {
			service = stack
		}
	}
	if len(service.Resources) != 2 {
		t.Fatalf("service resources = %d, want 2", len(service.Resources))
	}
	if service.Resources[0].Attributes["keys"] == nil {
		t.Error("resource attributes did not decode")
	}
	if len(service.Rules) != 3 {
		t.Fatalf("rules = %d, want 3", len(service.Rules))
	}
	if got := service.Rules[0].Params["key"]; got != "API_KEY" {
		t.Errorf("inline rule param key = %v, want API_KEY", got)
	}
	if got := service.Rules[0].Params["value"]; got != 16 {
		t.Errorf("inline rule param value = %v, want 16", got)
	}
	if len(service.Consumes) != 1 || service.Consumes[0].Item != "payment_events.fifo" {
		t.Errorf("consumes did not decode: %+v", service.Consumes)
	}
}

func TestUnknownFieldRejected(t *testing.T) {
	_, err := manifest.Load(fixture("unknown_field.yaml"))
	if err == nil {
		t.Fatal("expected a strict-decoding error")
	}
	if !strings.Contains(err.Error(), "not found") {
		t.Errorf("error %q does not name the unknown field", err)
	}
}

func TestUnquotedVersionStringRejectedByValidation(t *testing.T) {
	path := writeManifest(t, t.TempDir(), "unquoted.yaml", `version: 1
schema:
  resources:
    cluster:
      attributes:
        engine_version: {type: string}
stacks:
  - name: infra
    slug: infra
    driver: terraform
    resources:
      - type: cluster
        name: c
        attributes:
          engine_version: 16.4
`)
	_, err := manifest.Load(path)
	if err == nil {
		t.Fatal("expected an unquoted float to fail string validation")
	}
	if !strings.Contains(err.Error(), "must be string") {
		t.Errorf("error %q does not report the type failure", err)
	}
}

func TestMissingFile(t *testing.T) {
	_, err := manifest.Load(filepath.Join(t.TempDir(), "missing.yaml"))
	if err == nil {
		t.Fatal("expected a missing-file error")
	}
	if !strings.Contains(err.Error(), "cannot read") {
		t.Errorf("error %q does not report the read failure", err)
	}
}
