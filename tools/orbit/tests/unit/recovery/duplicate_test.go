package recovery_test

import (
	"context"
	"strings"
	"testing"

	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/manifest"
	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/newrelic"
	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/recovery"
)

func TestGenerateRefusesDuplicateLiveBoardNames(t *testing.T) {
	live := &fakeLive{boards: []newrelic.Board{
		{ID: "g1", Name: "detectai-web (prod)"},
		{ID: "g2", Name: "detectai-web (prod)"},
	}}
	gen := recovery.New(live)
	stack := manifest.Stack{Name: "observability", Slug: "observability", TerraformRoot: fixtureRoot(t)}
	env := map[string]string{
		"TF_VAR_newrelic_api_key":    "NRAK-key",
		"TF_VAR_newrelic_account_id": "123456",
		"TF_VAR_newrelic_region":     "EU",
	}
	_, _, err := gen.Generate(context.Background(), stack, env)
	if err == nil || !strings.Contains(err.Error(), "duplicate live board") {
		t.Fatalf("err = %v, want duplicate live board refusal", err)
	}
}
