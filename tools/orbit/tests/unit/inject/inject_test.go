package inject_test

import (
	"strings"
	"testing"

	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/inject"
	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/values"
)

func TestRulePrecedenceAndPlaneFilter(t *testing.T) {
	m := loadManifest(t, `version: 1
project: detectai
planes:
  aws: {}
  floci: {endpoint: http://localhost:4566}
defaults:
  region: ap-southeast-2
layers:
  - name: secrets
    defaults:
      recovery_window: 30
      inject:
        - {var: TF_VAR_region, manifest: region}
        - {var: TF_VAR_window, manifest: recovery_window}
        - {var: TF_VAR_window, value: "0", planes: [floci]}
    stacks:
      - name: svc
        slug: svc
        driver: terraform
        inject:
          - {var: TF_VAR_region, value: overridden}
`)
	stack := m.Stacks[0]

	aws, err := inject.Build(m, stack, values.Values{}, "aws", "123")
	if err != nil {
		t.Fatal(err)
	}
	if aws.Env["TF_VAR_region"] != "overridden" {
		t.Errorf("stack rule did not override defaults: %q", aws.Env["TF_VAR_region"])
	}
	if aws.Env["TF_VAR_window"] != "30" {
		t.Errorf("window = %q, want 30", aws.Env["TF_VAR_window"])
	}

	floci, err := inject.Build(m, stack, values.Values{}, "floci", "123")
	if err != nil {
		t.Fatal(err)
	}
	if floci.Env["TF_VAR_window"] != "0" {
		t.Errorf("floci window = %q, want 0", floci.Env["TF_VAR_window"])
	}
}

func TestProjectManifestSource(t *testing.T) {
	m := loadManifest(t, `version: 1
project: otherproj
planes:
  aws: {}
layers:
  - name: secrets
    defaults:
      inject:
        - {var: TF_VAR_project, manifest: project}
        - {var: TF_VAR_SLUG, manifest: slug}
    stacks:
      - name: svc
        slug: svc
        driver: terraform
`)
	result, err := inject.Build(m, m.Stacks[0], values.Values{}, "aws", "123")
	if err != nil {
		t.Fatal(err)
	}
	if result.Env["TF_VAR_project"] != "otherproj" {
		t.Errorf("TF_VAR_project = %q, want otherproj", result.Env["TF_VAR_project"])
	}
	if result.Env["TF_VAR_SLUG"] != "svc" {
		t.Errorf("TF_VAR_SLUG = %q, want svc", result.Env["TF_VAR_SLUG"])
	}
}

func TestSourcesAndFormats(t *testing.T) {
	m := loadManifest(t, `version: 1
project: detectai
planes:
  aws: {}
  floci: {endpoint: http://localhost:4566}
defaults:
  region: ap-southeast-2
layers:
  - name: secrets
    defaults:
      inject:
        - {var: LITERAL, value: "hello"}
        - {var: FROM_VALUES, values: API_KEY}
        - {var: SLUG, manifest: slug}
        - {var: ENDPOINT, manifest: plane_endpoint}
        - {var: WITH_DEFAULT, values: MISSING, default: fallback}
        - {var: AS_JSON, value: "text", format: json}
        - {var: AS_CSV, values: LIST, format: csv_json}
    stacks:
      - name: svc
        slug: my-svc
        driver: terraform
`)
	loaded := values.Values{"API_KEY": "secret", "LIST": "a, b,,c"}
	result, err := inject.Build(m, m.Stacks[0], loaded, "floci", "000000000000")
	if err != nil {
		t.Fatal(err)
	}

	want := map[string]string{
		"LITERAL":      "hello",
		"FROM_VALUES":  "secret",
		"SLUG":         "my-svc",
		"WITH_DEFAULT": "fallback",
		"AS_JSON":      `"text"`,
		"AS_CSV":       `["a","b","c"]`,
	}
	for key, expected := range want {
		if result.Env[key] != expected {
			t.Errorf("%s = %q, want %q", key, result.Env[key], expected)
		}
	}
	if got := result.Env["ENDPOINT"]; got != "http://localhost:4566" {
		t.Errorf("ENDPOINT = %q, want the floci endpoint", got)
	}
}

func TestUnresolvedRuleWithoutDefaultErrors(t *testing.T) {
	m := loadManifest(t, `version: 1
project: detectai
planes:
  aws: {}
layers:
  - name: secrets
    stacks:
      - name: svc
        slug: svc
        driver: terraform
        inject:
          - {var: SKIPPED, values: ALSO_MISSING}
          - {var: ENDPOINT, manifest: plane_endpoint}
`)
	_, err := inject.Build(m, m.Stacks[0], values.Values{}, "aws", "123456789012")
	if err == nil {
		t.Fatal("unresolved rules without defaults must error, not silently skip")
	}
	for _, want := range []string{"SKIPPED", "ENDPOINT"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q does not name unresolved rule %s", err, want)
		}
	}
}

func TestLedgerUsesSchemaVariableAndAttributes(t *testing.T) {
	m := loadManifest(t, `version: 1
project: detectai
planes:
  aws: {}
schema:
  resources:
    novel_type:
      tf_module: novel
      tf_var: widgets
      attributes:
        size: {type: int}
layers:
  - name: infra
    stacks:
      - name: svc
        slug: svc
        driver: terraform
    components:
      - id: novel
        stack: svc
        resources:
          - type: novel_type
            name: first
            attributes:
              size: 3
`)
	result, err := inject.Build(m, m.Stacks[0], values.Values{}, "aws", "123")
	if err != nil {
		t.Fatal(err)
	}
	ledger := decodeJSON(t, result.Env["TF_VAR_widgets"])
	entry, ok := ledger["first"].(map[string]any)
	if !ok {
		t.Fatalf("ledger = %v", ledger)
	}
	if entry["name"] != "first" || entry["size"] != float64(3) {
		t.Errorf("entry = %v", entry)
	}
}

func TestValuesShapeUsesDeclaredKeys(t *testing.T) {
	m := loadManifest(t, `version: 1
project: detectai
planes:
  aws: {}
schema:
  resources:
    novel_values:
      tf_var: settings
      tf_var_shape: values
      attributes:
        keys: {type: list}
        optional_keys: {type: list}
layers:
  - name: secrets
    stacks:
      - name: svc
        slug: svc
        driver: terraform
    components:
      - id: settings
        stack: svc
        resources:
          - type: novel_values
            name: config
            attributes:
              optional_keys: [EMPTY]
              keys: [A, B, EMPTY]
`)
	loaded := values.Values{"A": "one", "B": "two", "EMPTY": ""}
	result, err := inject.Build(m, m.Stacks[0], loaded, "aws", "123")
	if err != nil {
		t.Fatal(err)
	}
	got := decodeJSON(t, result.Env["TF_VAR_settings"])
	if got["A"] != "one" || got["B"] != "two" {
		t.Errorf("values ledger = %v", got)
	}
	if _, exists := got["EMPTY"]; exists {
		t.Error("empty value should not be seeded")
	}
}

func TestLedgerFiltersResourcesByPlane(t *testing.T) {
	m := loadManifest(t, `version: 1
project: detectai
planes:
  aws: {}
  floci: {}
schema:
  resources:
    cloud_only:
      planes: [aws]
      tf_module: cloud
      tf_var: cloud_things
      attributes:
        name: {type: string}
layers:
  - name: infra
    stacks:
      - name: svc
        slug: svc
        driver: terraform
    components:
      - id: cloud
        stack: svc
        resources:
          - type: cloud_only
            name: one
`)
	floci, err := inject.Build(m, m.Stacks[0], values.Values{}, "floci", "123")
	if err != nil {
		t.Fatal(err)
	}
	if got := floci.Env["TF_VAR_cloud_things"]; got != "{}" {
		t.Errorf("floci ledger = %q, want {}", got)
	}
	aws, err := inject.Build(m, m.Stacks[0], values.Values{}, "aws", "123")
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := decodeJSON(t, aws.Env["TF_VAR_cloud_things"])["one"]; !ok {
		t.Error("aws ledger is missing the resource")
	}
}

func TestBackendDerivation(t *testing.T) {
	m := loadManifest(t, `version: 1
project: detectai
planes:
  aws: {}
  floci: {endpoint: http://localhost:4566}
defaults:
  region: ap-southeast-2
layers:
  - name: infra
    stacks:
      - name: svc
        slug: my-svc
        driver: terraform
`)
	aws, err := inject.Build(m, m.Stacks[0], values.Values{}, "aws", "123456789012")
	if err != nil {
		t.Fatal(err)
	}
	if aws.Backend.Bucket != "detectai-my-svc-tfstate-123456789012" {
		t.Errorf("bucket = %q", aws.Backend.Bucket)
	}
	if aws.Backend.Key != "my-svc/terraform.tfstate" {
		t.Errorf("key = %q", aws.Backend.Key)
	}
	if aws.Backend.Region != "ap-southeast-2" || aws.Backend.Endpoint != "" {
		t.Errorf("backend = %+v", aws.Backend)
	}

	floci, err := inject.Build(m, m.Stacks[0], values.Values{}, "floci", "000000000000")
	if err != nil {
		t.Fatal(err)
	}
	if floci.Backend.Key != "my-svc/floci/terraform.tfstate" {
		t.Errorf("floci key = %q", floci.Backend.Key)
	}
	if floci.Backend.Endpoint != "http://localhost:4566" {
		t.Errorf("floci endpoint = %q", floci.Backend.Endpoint)
	}
}
