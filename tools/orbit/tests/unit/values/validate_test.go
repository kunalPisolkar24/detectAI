package values_test

import (
	"strings"
	"testing"

	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/values"
)

func TestValidateValuesAcceptsSatisfiedRules(t *testing.T) {
	loaded := values.Values{
		"API_KEY":                     "abcdefghijklmnop",
		"OTEL_EXPORTER_OTLP_ENDPOINT": "http://localhost:4318",
		"LICENSE_KEY":                 "0123456789abcdef",
		"AWS_REGION":                  "ap-southeast-2",
		"ENV_TYPE":                    "dev",
	}
	if errs := values.ValidateValues(ruleStack(), loaded); len(errs) > 0 {
		t.Fatalf("unexpected validation errors: %s", errs)
	}
}

func TestValidateValuesCollectsViolations(t *testing.T) {
	loaded := values.Values{
		"API_KEY":                     "short",
		"OTEL_EXPORTER_OTLP_ENDPOINT": "ftp://localhost:4318",
		"AWS_REGION":                  "not-a-region",
		"ENV_TYPE":                    "staging",
		"SECRET_RECOVERY_WINDOW":      "4",
	}
	errs := values.ValidateValues(ruleStack(), loaded)
	if len(errs) < 5 {
		t.Fatalf("got %d errors, want at least 5: %s", len(errs), errs)
	}
	text := errs.Error()
	for _, want := range []string{
		"API_KEY", "LICENSE_KEY", "must use one of", "AWS_REGION", "ENV_TYPE", "SECRET_RECOVERY_WINDOW",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("errors %q do not contain %q", text, want)
		}
	}
}

func TestUndeclaredKeysAreLocalOnly(t *testing.T) {
	loaded := values.Values{"API_KEY": "abcdefghijklmnop", "LOCAL_ONLY": "anything"}
	if errs := values.ValidateValues(ruleStack(), loaded); len(errs) > 0 {
		t.Fatalf("undeclared key should be ignored: %s", errs)
	}
}

func TestAbsentUrlSeedsNothing(t *testing.T) {
	loaded := values.Values{"API_KEY": "abcdefghijklmnop"}
	if errs := values.ValidateValues(ruleStack(), loaded); len(errs) > 0 {
		t.Fatalf("empty URL should not be validated: %s", errs)
	}
}

func TestFingerprintAndDescribe(t *testing.T) {
	first := values.Fingerprint("abcdefghijklmnop")
	if len(first) != 12 {
		t.Errorf("fingerprint = %q, want 12 hex chars", first)
	}
	if first != values.Fingerprint("abcdefghijklmnop") {
		t.Error("fingerprint is not deterministic")
	}
	description := values.Describe("API_KEY", "abcdefghijklmnop")
	if description != "API_KEY *** (16 chars, hidden)" {
		t.Errorf("description = %q", description)
	}
	if strings.Contains(description, "abcdefghijklmnop") {
		t.Error("description leaked the value")
	}
}
