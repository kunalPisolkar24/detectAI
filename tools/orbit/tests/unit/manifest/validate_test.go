package manifest_test

import (
	"strings"
	"testing"

	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/manifest"
)

func TestInvalidFixtures(t *testing.T) {
	cases := []struct {
		file string
		want string
	}{
		{"duplicate_slug.yaml", "duplicate slug"},
		{"bad_resource.yaml", "unknown resource type"},
		{"bad_rule.yaml", "is not declared by a resource"},
		{"bad_refs.yaml", "is not a declared stack"},
	}
	for _, tc := range cases {
		t.Run(tc.file, func(t *testing.T) {
			_, err := manifest.Load(fixture(tc.file))
			if err == nil {
				t.Fatal("expected a validation error")
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Errorf("error %q does not contain %q", err, tc.want)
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
	want := "error: stacks[0].resources[0].type: unknown resource type \"unknown_type\"\n" +
		"error: stacks[0].resources[1].attributes.engine: must be one of [redis]\n" +
		"error: stacks[0].resources[1].attributes.max_gb: must be at most 5\n" +
		"error: stacks[0].resources[2].name: duplicate resource name \"two\""
	if err.Error() != want {
		t.Errorf("errors =\n%s\nwant\n%s", err, want)
	}
}

func TestDefaultsValidation(t *testing.T) {
	path := writeManifest(t, t.TempDir(), "bad-defaults.yaml", `version: 2
defaults:
  region: not-a-region
  recovery_window: 4
stacks: []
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

func TestDuplicateDeclaredKey(t *testing.T) {
	path := writeManifest(t, t.TempDir(), "duplicate-key.yaml", `version: 1
schema:
  resources:
    blob:
      attributes:
        keys: {type: list}
stacks:
  - name: svc
    slug: svc
    driver: terraform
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
