package inject_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/inject"
	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/values"
)

const completenessCatalog = `version: 1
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
              optional_keys: [MAYBE]
              keys: [REQUIRED_KEY, MAYBE]
`

func TestInjectMissingRequiredKeyFails(t *testing.T) {
	m := loadManifest(t, completenessCatalog)
	_, err := inject.Build(m, m.Stacks[0], values.Values{"MAYBE": "x"}, "aws", "123")
	if err == nil || !strings.Contains(err.Error(), "REQUIRED_KEY") {
		t.Fatalf("err = %v, want missing REQUIRED_KEY error", err)
	}
}

func TestInjectOptionalKeyMayBeAbsent(t *testing.T) {
	m := loadManifest(t, completenessCatalog)
	result, err := inject.Build(m, m.Stacks[0], values.Values{"REQUIRED_KEY": "v"}, "aws", "123")
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]string
	if err := json.Unmarshal([]byte(result.Env["TF_VAR_settings"]), &got); err != nil {
		t.Fatal(err)
	}
	if got["REQUIRED_KEY"] != "v" {
		t.Errorf("settings = %v", got)
	}
	if _, exists := got["MAYBE"]; exists {
		t.Errorf("absent optional key should not be seeded: %v", got)
	}

	// Backend-only builds (state inspection) skip completeness.
	if _, err := inject.BuildBackendOnly(m, m.Stacks[0], values.Values{}, "aws", "123"); err != nil {
		t.Errorf("backend-only build = %v, want nil", err)
	}
}
