package secretsverify_test

import (
	"context"
	"testing"

	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/driver"
	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/manifest"
	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/secretsverify"
	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/values"
)

func TestVerifyReportNothingToVerifyErrors(t *testing.T) {
	v := &secretsverify.Verifier{Resources: func(string) []manifest.Resource { return nil }}
	_, err := v.VerifyReport(context.Background(), "floci", manifest.Stack{Name: "svc"}, driver.Backend{}, nil, values.Values{})
	if err == nil {
		t.Fatal("verifying a stack with no secrets resources must error, not pass vacuously")
	}
}

func TestVerifyReportZeroMatchedErrors(t *testing.T) {
	v := fixtureVerifier(&fakeSSM{}, &fakeSecrets{})
	v.Resources = func(string) []manifest.Resource {
		return []manifest.Resource{{Type: "ssm_parameters", Name: "/detectai/chats/", Attributes: map[string]any{
			"keys":          []any{"OPTIONAL_KEY"},
			"optional_keys": []any{"OPTIONAL_KEY"},
		}}}
	}
	_, err := v.VerifyReport(context.Background(), "floci", manifest.Stack{Name: "svc"}, driver.Backend{}, nil, values.Values{})
	if err == nil {
		t.Fatal("verifying with zero matched keys must error, not report success")
	}
}

func TestVerifyReportStaleDeclaredSSMExtraIsFinding(t *testing.T) {
	v := fixtureVerifier(cleanSSM(), &fakeSecrets{hasBlob: true, blob: cleanBlob()})
	// UNSET_KEY is declared optional but live with a stale value and no
	// value in the loaded set: cleanSSM does not contain it, so add via a
	// dedicated fake is unnecessary — use a loaded set missing PORT while
	// live PORT exists.
	loaded := fixtureLoaded()
	delete(loaded, "PORT")
	_, err := v.VerifyReport(context.Background(), "floci", manifest.Stack{Name: "chats"}, driver.Backend{}, nil, loaded)
	if err == nil {
		t.Fatal("a declared SSM key live with no values-file value must be a finding (stale credential)")
	}
}
