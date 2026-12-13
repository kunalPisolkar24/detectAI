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
	var service manifest.Stack
	for _, stack := range m.Stacks {
		if stack.Name == "document-parser" {
			service = stack
		}
	}
	resources := m.ResourcesForStack(service.Name)
	if len(resources) != 2 {
		t.Fatalf("service resources = %d, want 2", len(resources))
	}
	if resources[0].Attributes["keys"] == nil {
		t.Error("resource attributes did not decode")
	}
	rules := m.RulesForStack(service.Name)
	if len(rules) != 3 {
		t.Fatalf("rules = %d, want 3", len(rules))
	}
	if got := rules[0].Params["key"]; got != "API_KEY" {
		t.Errorf("inline rule param key = %v, want API_KEY", got)
	}
	if got := rules[0].Params["value"]; got != 16 {
		t.Errorf("inline rule param value = %v, want 16", got)
	}
	bindings := m.BindingsForStack(service.Name)
	if len(bindings) != 1 || bindings[0].Item != "payment_events.fifo" {
		t.Errorf("consumes did not decode: %+v", bindings)
	}
}

func TestLoadAbsolutizesTerraformRoot(t *testing.T) {
	m := loadOrFatal(t, fixture("valid.yaml"))
	for _, stack := range m.Stacks {
		if stack.TerraformRoot == "" {
			continue
		}
		if !filepath.IsAbs(stack.TerraformRoot) {
			t.Errorf("stack %q terraform root = %q, want an absolute path", stack.Name, stack.TerraformRoot)
		}
		if want := filepath.Join(m.Dir, "iac", "config", "terraform"); stack.Name == "document-parser" && stack.TerraformRoot != want {
			t.Errorf("document-parser terraform root = %q, want %q", stack.TerraformRoot, want)
		}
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
project: detectai
schema:
  resources:
    cluster:
      tf_module: cluster
      attributes:
        engine_version: {type: string}
layers:
  - name: infra
    stacks:
      - name: infra
        slug: infra
        driver: terraform
    components:
      - id: db
        stack: infra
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

func TestProjectTokenExpandsNames(t *testing.T) {
	path := writeManifest(t, t.TempDir(), "project-names.yaml", `version: 1
project: otherproj
schema:
  resources:
    sqs_queue:
      tf_module: queues
      tf_var: queues
      attributes:
        name: {type: string, required: true}
    blob:
      tf_var: blob
      tf_var_shape: values
      attributes:
        keys: {type: list, required: true}
layers:
  - name: infra
    stacks:
      - name: infra
        slug: infra
        driver: terraform
        seeder_role: ${project}-infra-seeder
    components:
      - id: cache
        stack: infra
        resources:
          - type: sqs_queue
            name: ${project}-dev-cache
        provides: [cache_urls]
  - name: secrets
    stacks:
      - name: svc
        slug: svc
        driver: terraform
    components:
      - id: blob
        stack: svc
        resources:
          - type: blob
            name: ${project}/svc/secrets
            attributes:
              keys: [API_KEY]
        provides: [blob_keys]
  - name: deployment
    components:
      - id: app
        stack: svc
        consumes:
          - key: API_KEY
            stack: infra
            output: cache_urls
            item: "${project}-dev-cache"
`)
	m := loadOrFatal(t, path)
	if m.Project != "otherproj" {
		t.Fatalf("project = %q, want otherproj", m.Project)
	}
	for _, stack := range m.Stacks {
		if stack.Name == "infra" && stack.SeederRole != "otherproj-infra-seeder" {
			t.Errorf("infra seeder role = %q, want otherproj-infra-seeder", stack.SeederRole)
		}
	}
	found := map[string]bool{}
	for _, resource := range m.ResourcesForStack("infra") {
		found[resource.Name] = true
	}
	for _, resource := range m.ResourcesForStack("svc") {
		found[resource.Name] = true
	}
	for _, want := range []string{"otherproj-dev-cache", "otherproj/svc/secrets"} {
		if !found[want] {
			t.Errorf("expanded resource %q not found in %v", want, found)
		}
	}
	bindings := m.BindingsForStack("svc")
	if len(bindings) != 1 || bindings[0].Item != "otherproj-dev-cache" {
		t.Errorf("consumes item did not expand with its provider resource: %+v", bindings)
	}
}

func TestLayerDefaultsFlattened(t *testing.T) {
	path := writeManifest(t, t.TempDir(), "layer-defaults.yaml", `version: 1
project: detectai
planes:
  floci: {}
layers:
  - name: secrets
    planes: [floci]
    defaults:
      recovery_window: 30
      inject:
        - {var: FROM_LAYER, value: layer}
    stacks:
      - name: svc
        slug: svc
        driver: terraform
        inject:
          - {var: FROM_STACK, value: stack}
    components:
      - id: svc
        stack: svc
`)
	m := loadOrFatal(t, path)
	stack := m.Stacks[0]
	if len(stack.Inject) != 2 || stack.Inject[0].Var != "FROM_LAYER" || stack.Inject[1].Var != "FROM_STACK" {
		t.Errorf("stack inject = %+v, want layer rules before stack rules", stack.Inject)
	}
	if stack.RecoveryWindow != 30 {
		t.Errorf("stack recovery window = %d, want 30", stack.RecoveryWindow)
	}
	component := m.Components[0]
	if component.Layer != "secrets" {
		t.Errorf("component layer = %q, want secrets", component.Layer)
	}
	if len(component.Planes) != 1 || component.Planes[0] != "floci" {
		t.Errorf("component planes = %v, want [floci]", component.Planes)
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
