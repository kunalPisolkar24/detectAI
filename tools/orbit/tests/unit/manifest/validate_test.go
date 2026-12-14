package manifest_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/manifest"
)

func TestInvalidFixtures(t *testing.T) {
	cases := []struct {
		file  string
		wants []string
	}{
		{"duplicate_slug.yaml", []string{"duplicate slug"}},
		{"bad_resource.yaml", []string{"unknown resource type"}},
		{"bad_rule.yaml", []string{"is not declared by a resource"}},
		{"bad_refs.yaml", []string{"is not a declared stack", "is not a declared component"}},
	}
	for _, tc := range cases {
		t.Run(tc.file, func(t *testing.T) {
			_, err := manifest.Load(fixture(tc.file))
			if err == nil {
				t.Fatal("expected a validation error")
			}
			for _, want := range tc.wants {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("error %q does not contain %q", err, want)
				}
			}
		})
	}
}

func TestValidationCollectsEveryError(t *testing.T) {
	_, err := manifest.Load(fixture("bad_resource.yaml"))
	if err == nil {
		t.Fatal("expected validation errors")
	}
	if n := strings.Count(err.Error(), "error: "); n < 3 {
		t.Errorf("got %d collected errors, want at least 3: %q", n, err)
	}
}

func TestValidationErrorOrderIsStable(t *testing.T) {
	_, err := manifest.Load(fixture("bad_resource.yaml"))
	if err == nil {
		t.Fatal("expected validation errors")
	}
	want := "error: components[0].resources[0].type: unknown resource type \"unknown_type\"\n" +
		"error: components[0].resources[1].attributes.engine: must be one of [redis]\n" +
		"error: components[0].resources[1].attributes.max_gb: must be at most 5\n" +
		"error: components[0].resources[2].name: duplicate cache resource named \"two\" in stack \"infra\""
	if err.Error() != want {
		t.Errorf("errors =\n%s\nwant\n%s", err, want)
	}
}

func TestDefaultsValidation(t *testing.T) {
	path := writeManifest(t, t.TempDir(), "bad-defaults.yaml", `version: 2
defaults:
  region: not-a-region
layers:
  - name: infra
    defaults:
      recovery_window: 4
`)
	_, err := manifest.Load(path)
	if err == nil {
		t.Fatal("expected validation errors")
	}
	for _, want := range []string{"must be 1", "not a region code", "between 7 and 30"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q does not contain %q", err, want)
		}
	}
}

func projectCatalog(project, slug string) string {
	return fmt.Sprintf(`version: 1
project: %s
schema:
  resources:
    blob:
      tf_var: blob
      tf_var_shape: values
      attributes:
        keys: {type: list, required: true}
layers:
  - name: secrets
    stacks:
      - name: svc
        slug: %s
        driver: terraform
    components:
      - id: blob
        stack: svc
        resources:
          - type: blob
            name: a
            attributes:
              keys: [API_KEY]
`, project, slug)
}

func TestProjectRequiredAndValidated(t *testing.T) {
	cases := []struct {
		name    string
		project string
		slug    string
		want    string
	}{
		{"missing", "", "svc", "project: is required"},
		{"invalid", "DetectAI_Upper", "svc", "must be lowercase letters, digits and hyphens"},
		{"bucket over limit", strings.Repeat("a", 32), "infrastack", "63-character S3 limit"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			content := projectCatalog(tc.project, tc.slug)
			if tc.project == "" {
				content = strings.Replace(content, "project: \n", "", 1)
			}
			path := writeManifest(t, t.TempDir(), "project.yaml", content)
			_, err := manifest.Load(path)
			if err == nil {
				t.Fatal("expected a validation error")
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Errorf("error %q does not contain %q", err, tc.want)
			}
		})
	}

	t.Run("bucket exactly at limit", func(t *testing.T) {
		path := writeManifest(t, t.TempDir(), "project.yaml", projectCatalog(strings.Repeat("a", 31), "infrastack"))
		if _, err := manifest.Load(path); err != nil {
			t.Fatalf("31-char project + 10-char slug should fit the bucket limit: %v", err)
		}
	})
}

func TestDuplicateDeclaredKey(t *testing.T) {
	path := writeManifest(t, t.TempDir(), "duplicate-key.yaml", `version: 1
project: detectai
schema:
  resources:
    blob:
      tf_var: blob
      tf_var_shape: values
      attributes:
        keys: {type: list}
layers:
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
            name: a
            attributes:
              keys: [API_KEY]
          - type: blob
            name: b
            attributes:
              keys: [API_KEY]
`)
	_, err := manifest.Load(path)
	if err == nil {
		t.Fatal("expected a duplicate key error")
	}
	if !strings.Contains(err.Error(), "declared more than once") {
		t.Errorf("error %q does not report the duplicate key", err)
	}
}

func TestUnreferencedPolicyRejected(t *testing.T) {
	path := writeManifest(t, t.TempDir(), "unreferenced-policy.yaml", `version: 1
project: detectai
policies:
  unused:
    - sid: ReadThings
      actions: [s3:GetObject]
      resources: ["*"]
layers: []
`)
	_, err := manifest.Load(path)
	if err == nil {
		t.Fatal("expected an unreferenced policy error")
	}
	if !strings.Contains(err.Error(), "is not referenced by any stack") {
		t.Errorf("error %q does not report the unreferenced policy", err)
	}
}

func TestPolicyNameReferenceResolves(t *testing.T) {
	path := writeManifest(t, t.TempDir(), "policy-refs.yaml", `version: 1
project: detectai
defaults:
  seeder_policy: [state_bucket]
policies:
  state_bucket:
    - sid: RunTerraform
      actions: [s3:CreateBucket]
      resources: ["arn:aws:s3:::detectai-${slug}-tfstate-${account}"]
  fabric:
    - sid: ManageQueue
      actions: [sqs:CreateQueue]
      resources: ["arn:aws:sqs:${region}:${account}:${resources:sqs_queue}"]
schema:
  resources:
    sqs_queue:
      tf_module: queues
      tf_var: queues
      attributes:
        name: {type: string}
layers:
  - name: infra
    stacks:
      - name: infra
        slug: infra
        driver: terraform
        seeder_policy: [fabric]
    components:
      - id: queue
        stack: infra
        resources:
          - {type: sqs_queue, name: events}
`)
	m := loadOrFatal(t, path)
	if len(m.Defaults.SeederPolicy) != 1 || m.Defaults.SeederPolicy[0] != "state_bucket" {
		t.Errorf("default seeder policy = %v, want [state_bucket]", m.Defaults.SeederPolicy)
	}
	if len(m.Stacks[0].SeederPolicy) != 1 || m.Stacks[0].SeederPolicy[0] != "fabric" {
		t.Errorf("stack seeder policy = %v, want [fabric]", m.Stacks[0].SeederPolicy)
	}
	for _, name := range []string{"state_bucket", "fabric"} {
		if _, ok := m.Policies[name]; !ok {
			t.Errorf("policy %q did not decode", name)
		}
	}
}
