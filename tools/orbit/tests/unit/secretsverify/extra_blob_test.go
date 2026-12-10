package secretsverify_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/driver"
	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/manifest"
	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/secretsverify"
	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/values"
)

func TestVerifyExtraBlobKeyIsFinding(t *testing.T) {
	data, _ := json.Marshal(map[string]string{
		"API_KEY":    "supersecretkey123",
		"MONGO_URI":  "mongodb://example",
		"EXTRA_BLOB": "surprise",
	})
	smClient := &fakeSecrets{hasBlob: true, blob: string(data)}
	rows, err := reportAgainst(t, cleanSSM(), smClient)
	if err == nil || !strings.Contains(err.Error(), "EXTRA_BLOB") {
		t.Fatalf("err = %v, want extra blob key finding", err)
	}
	if got := rowStatus(t, rows, "secret", "EXTRA_BLOB"); got != "extra" {
		t.Errorf("EXTRA_BLOB row = %q, want extra", got)
	}
}

func TestVerifyRequiredKeyWithoutValueIsFinding(t *testing.T) {
	verifier := &secretsverify.Verifier{
		Resources: func(string) []manifest.Resource {
			return []manifest.Resource{{Type: "ssm_parameters", Name: "/detectai/chats/", Attributes: map[string]any{
				"keys": []any{"PORT"},
			}}}
		},
		NewSSM: func(string, driver.Backend, map[string]string) (secretsverify.SSMLister, error) {
			return &fakeSSM{}, nil
		},
		NewSecrets: func(string, driver.Backend, map[string]string) (secretsverify.SecretReader, error) {
			return &fakeSecrets{}, nil
		},
	}
	stack := manifest.Stack{Name: "chats", Slug: "chats"}
	_, err := verifier.VerifyReport(context.Background(), "aws", stack, driver.Backend{Region: "ap-southeast-2"}, nil, values.Values{})
	if err == nil || !strings.Contains(err.Error(), "PORT") {
		t.Fatalf("err = %v, want required PORT missing finding", err)
	}
}
