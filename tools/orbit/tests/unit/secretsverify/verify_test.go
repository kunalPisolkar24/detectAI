package secretsverify_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/secretsmanager"
	"github.com/aws/aws-sdk-go-v2/service/ssm"
	ssmtypes "github.com/aws/aws-sdk-go-v2/service/ssm/types"
	"github.com/aws/smithy-go"

	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/driver"
	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/manifest"
	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/secretsverify"
	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/values"
)

type fakeSSM struct {
	pages    [][]ssmtypes.Parameter
	tokens   []string
	calls    int
	paths    []string
	decrypt  []bool
	nextToks []string
}

func (f *fakeSSM) GetParametersByPath(_ context.Context, params *ssm.GetParametersByPathInput, _ ...func(*ssm.Options)) (*ssm.GetParametersByPathOutput, error) {
	f.paths = append(f.paths, aws.ToString(params.Path))
	f.decrypt = append(f.decrypt, aws.ToBool(params.WithDecryption))
	f.nextToks = append(f.nextToks, aws.ToString(params.NextToken))
	page := f.calls
	f.calls++
	output := &ssm.GetParametersByPathOutput{}
	if page < len(f.pages) {
		output.Parameters = f.pages[page]
	}
	if page < len(f.tokens) && f.tokens[page] != "" {
		output.NextToken = &f.tokens[page]
	}
	return output, nil
}

type fakeSecrets struct {
	describe    *secretsmanager.DescribeSecretOutput
	describeErr error
	blob        string
	hasBlob     bool
	blobErr     error
	deleted     []string
	deleteErr   error
	forced      []bool
}

func (f *fakeSecrets) DescribeSecret(_ context.Context, _ *secretsmanager.DescribeSecretInput, _ ...func(*secretsmanager.Options)) (*secretsmanager.DescribeSecretOutput, error) {
	if f.describeErr != nil {
		return nil, f.describeErr
	}
	if f.describe == nil {
		return &secretsmanager.DescribeSecretOutput{Name: aws.String("detectai/chats/secrets")}, nil
	}
	return f.describe, nil
}

func (f *fakeSecrets) GetSecretValue(_ context.Context, _ *secretsmanager.GetSecretValueInput, _ ...func(*secretsmanager.Options)) (*secretsmanager.GetSecretValueOutput, error) {
	if f.blobErr != nil {
		return nil, f.blobErr
	}
	output := &secretsmanager.GetSecretValueOutput{}
	if f.hasBlob {
		output.SecretString = &f.blob
	}
	return output, nil
}

func (f *fakeSecrets) DeleteSecret(_ context.Context, params *secretsmanager.DeleteSecretInput, _ ...func(*secretsmanager.Options)) (*secretsmanager.DeleteSecretOutput, error) {
	f.deleted = append(f.deleted, aws.ToString(params.SecretId))
	f.forced = append(f.forced, aws.ToBool(params.ForceDeleteWithoutRecovery))
	return &secretsmanager.DeleteSecretOutput{}, f.deleteErr
}

func fixtureResources(string) []manifest.Resource {
	return []manifest.Resource{
		{Type: "secrets_blob", Name: "detectai/chats/secrets", Attributes: map[string]any{
			"keys": []any{"API_KEY", "MONGO_URI"},
		}},
		{Type: "ssm_parameters", Name: "/detectai/chats/", Attributes: map[string]any{
			"keys": []any{"PORT", "OTEL_SERVICE_NAME", "UNSET_KEY"},
		}},
	}
}

func fixtureVerifier(ssmClient *fakeSSM, smClient *fakeSecrets) *secretsverify.Verifier {
	return &secretsverify.Verifier{
		Resources: fixtureResources,
		NewSSM: func(string, driver.Backend, map[string]string) (secretsverify.SSMLister, error) {
			return ssmClient, nil
		},
		NewSecrets: func(string, driver.Backend, map[string]string) (secretsverify.SecretReader, error) {
			return smClient, nil
		},
	}
}

func fixtureLoaded() values.Values {
	return values.Values{
		"API_KEY":           "supersecretkey123",
		"MONGO_URI":         "mongodb://example",
		"PORT":              "4000",
		"OTEL_SERVICE_NAME": "chats",
	}
}

func cleanSSM() *fakeSSM {
	return &fakeSSM{pages: [][]ssmtypes.Parameter{{
		{Name: aws.String("/detectai/chats/PORT"), Value: aws.String("4000"), Type: ssmtypes.ParameterTypeString},
		{Name: aws.String("/detectai/chats/OTEL_SERVICE_NAME"), Value: aws.String("chats"), Type: ssmtypes.ParameterTypeString},
		{Name: aws.String("/detectai/chats/EXTRA"), Value: aws.String("surprise"), Type: ssmtypes.ParameterTypeString},
	}}}
}

func cleanBlob() string {
	data, _ := json.Marshal(map[string]string{
		"API_KEY":    "supersecretkey123",
		"MONGO_URI":  "mongodb://example",
		"EXTRA_BLOB": "surprise",
	})
	return string(data)
}

func verifyAgainst(t *testing.T, ssmClient *fakeSSM, smClient *fakeSecrets) ([]string, error) {
	t.Helper()
	stack := manifest.Stack{Name: "chats", Slug: "chats"}
	backend := driver.Backend{Region: "ap-southeast-2"}
	return fixtureVerifier(ssmClient, smClient).Verify(context.Background(), "aws", stack, backend, nil, fixtureLoaded())
}

func assertNoValuesLeaked(t *testing.T, notes []string, err error) {
	t.Helper()
	joined := strings.Join(notes, "\n")
	if err != nil {
		joined += err.Error()
	}
	for _, secret := range []string{"supersecretkey123", "mongodb://example"} {
		if strings.Contains(joined, secret) {
			t.Errorf("output leaked a secret value %q: %q", secret, joined)
		}
	}
}

func TestVerifyCleanWithWarnings(t *testing.T) {
	ssmClient := cleanSSM()
	smClient := &fakeSecrets{hasBlob: true, blob: cleanBlob()}

	notes, err := verifyAgainst(t, ssmClient, smClient)
	if err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(notes, "\n")
	for _, want := range []string{
		"ssm /detectai/chats/PORT len 4 fp " + values.Fingerprint("4000"),
		"secret API_KEY len 17 fp " + values.Fingerprint("supersecretkey123"),
		"warning: extra ssm parameter /detectai/chats/EXTRA",
		"warning: extra blob key EXTRA_BLOB",
		"note: /detectai/chats/UNSET_KEY declared but has no value; not seeded",
		"verify: seeded plane matches values (4 keys matched)",
	} {
		if !strings.Contains(joined, want) {
			t.Errorf("notes missing %q\n%s", want, joined)
		}
	}
	assertNoValuesLeaked(t, notes, err)
	if len(ssmClient.paths) != 1 || ssmClient.paths[0] != "/detectai/chats/" || !ssmClient.decrypt[0] {
		t.Errorf("ssm calls = %v decrypt=%v", ssmClient.paths, ssmClient.decrypt)
	}
}

func TestVerifyFindings(t *testing.T) {
	ssmClient := &fakeSSM{pages: [][]ssmtypes.Parameter{{
		{Name: aws.String("/detectai/chats/PORT"), Value: aws.String("9999")},
	}}}
	smClient := &fakeSecrets{hasBlob: true, blob: `{"API_KEY":"supersecretkey123","MONGO_URI":"mongodb://changed"}`}

	notes, err := verifyAgainst(t, ssmClient, smClient)
	if err == nil {
		t.Fatal("verify should fail on mismatch and missing keys")
	}
	for _, want := range []string{
		"PORT does not match values (expected fp " + values.Fingerprint("4000") + ")",
		"OTEL_SERVICE_NAME is missing from the live plane",
		"MONGO_URI does not match values",
	} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("err = %v, want %q", err, want)
		}
	}
	if !strings.Contains(strings.Join(notes, "\n"), "secret API_KEY len 17") {
		t.Errorf("matched rows should still be reported: %v", notes)
	}
	assertNoValuesLeaked(t, notes, err)
}

func TestVerifyBlobNoVersionAndPendingDeletion(t *testing.T) {
	deleted := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	smClient := &fakeSecrets{
		describe: &secretsmanager.DescribeSecretOutput{
			Name:        aws.String("detectai/chats/secrets"),
			DeletedDate: &deleted,
		},
	}
	notes, err := verifyAgainst(t, cleanSSM(), smClient)
	if err == nil {
		t.Fatal("verify should fail when the blob holds no version and the secret is pending deletion")
	}
	for _, want := range []string{"scheduled for deletion (deleted 2026-12-01)", "holds no version while values expect API_KEY, MONGO_URI"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("err = %v, want %q", err, want)
		}
	}
	assertNoValuesLeaked(t, notes, err)
}

func TestVerifySecretNotFound(t *testing.T) {
	smClient := &fakeSecrets{describeErr: &smithy.GenericAPIError{Code: "ResourceNotFoundException", Message: "not found"}}
	_, err := verifyAgainst(t, cleanSSM(), smClient)
	if err == nil || !strings.Contains(err.Error(), "does not exist on this plane") {
		t.Fatalf("err = %v", err)
	}
}

func TestVerifyPaginatesParameters(t *testing.T) {
	ssmClient := &fakeSSM{
		pages: [][]ssmtypes.Parameter{
			{{Name: aws.String("/detectai/chats/PORT"), Value: aws.String("4000")}},
			{{Name: aws.String("/detectai/chats/OTEL_SERVICE_NAME"), Value: aws.String("chats")}},
		},
		tokens: []string{"tok-1", ""},
	}
	smClient := &fakeSecrets{hasBlob: true, blob: cleanBlob()}

	notes, err := verifyAgainst(t, ssmClient, smClient)
	if err != nil {
		t.Fatal(err)
	}
	if ssmClient.calls != 2 || ssmClient.nextToks[1] != "tok-1" {
		t.Errorf("pagination calls = %d tokens = %v", ssmClient.calls, ssmClient.nextToks)
	}
	if !strings.Contains(strings.Join(notes, "\n"), "verify: seeded plane matches values") {
		t.Errorf("notes = %v", notes)
	}
}

func TestForceDelete(t *testing.T) {
	smClient := &fakeSecrets{}
	verifier := fixtureVerifier(cleanSSM(), smClient)
	backend := driver.Backend{Region: "ap-southeast-2"}

	notes, err := verifier.ForceDelete(context.Background(), "aws", backend, nil, "detectai/chats/secrets")
	if err != nil {
		t.Fatal(err)
	}
	if len(notes) != 1 || !strings.Contains(notes[0], "force-deleted secret detectai/chats/secrets") {
		t.Fatalf("notes = %v", notes)
	}
	if len(smClient.deleted) != 1 || smClient.deleted[0] != "detectai/chats/secrets" || len(smClient.forced) != 1 || !smClient.forced[0] {
		t.Errorf("delete calls = %v forced = %v", smClient.deleted, smClient.forced)
	}
}

func TestLiveEmptyAfterEmulatorRestart(t *testing.T) {
	smClient := &fakeSecrets{describeErr: &smithy.GenericAPIError{Code: "ResourceNotFoundException", Message: "not found"}}
	verifier := fixtureVerifier(&fakeSSM{}, smClient)
	backend := driver.Backend{Region: "ap-southeast-2"}

	empty, err := verifier.LiveEmpty(context.Background(), "floci", manifest.Stack{Name: "chats"}, backend, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !empty {
		t.Errorf("LiveEmpty = false, want true when the secret is missing and no parameters exist")
	}
}

func TestLiveNotEmptyWhenSecretExists(t *testing.T) {
	verifier := fixtureVerifier(&fakeSSM{}, &fakeSecrets{})
	backend := driver.Backend{Region: "ap-southeast-2"}

	empty, err := verifier.LiveEmpty(context.Background(), "floci", manifest.Stack{Name: "chats"}, backend, nil)
	if err != nil {
		t.Fatal(err)
	}
	if empty {
		t.Errorf("LiveEmpty = true, want false when the secret exists")
	}
}

func TestLiveNotEmptyWhenParametersExist(t *testing.T) {
	smClient := &fakeSecrets{describeErr: &smithy.GenericAPIError{Code: "ResourceNotFoundException", Message: "not found"}}
	verifier := fixtureVerifier(cleanSSM(), smClient)
	backend := driver.Backend{Region: "ap-southeast-2"}

	empty, err := verifier.LiveEmpty(context.Background(), "floci", manifest.Stack{Name: "chats"}, backend, nil)
	if err != nil {
		t.Fatal(err)
	}
	if empty {
		t.Errorf("LiveEmpty = true, want false when parameters exist even if the secret is missing")
	}
}

func TestLiveEmptySurfacesProbeErrors(t *testing.T) {
	smClient := &fakeSecrets{describeErr: &smithy.GenericAPIError{Code: "InternalError", Message: "boom"}}
	verifier := fixtureVerifier(&fakeSSM{}, smClient)
	backend := driver.Backend{Region: "ap-southeast-2"}

	if _, err := verifier.LiveEmpty(context.Background(), "floci", manifest.Stack{Name: "chats"}, backend, nil); err == nil {
		t.Fatalf("LiveEmpty error = nil, want the describe failure")
	}
}

func reportAgainst(t *testing.T, ssmClient *fakeSSM, smClient *fakeSecrets) ([]secretsverify.Row, error) {
	t.Helper()
	stack := manifest.Stack{Name: "chats", Slug: "chats"}
	backend := driver.Backend{Region: "ap-southeast-2"}
	return fixtureVerifier(ssmClient, smClient).VerifyReport(context.Background(), "aws", stack, backend, nil, fixtureLoaded())
}

func rowStatus(t *testing.T, rows []secretsverify.Row, kind, key string) string {
	t.Helper()
	for _, row := range rows {
		if row.Kind == kind && row.Key == key {
			return row.Status
		}
	}
	t.Fatalf("no %s row for key %q in %+v", kind, key, rows)
	return ""
}

func TestVerifyReportRows(t *testing.T) {
	smClient := &fakeSecrets{hasBlob: true, blob: cleanBlob()}
	rows, err := reportAgainst(t, cleanSSM(), smClient)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ kind, key, want string }{
		{"ssm", "EXTRA", "extra"},
		{"ssm", "PORT", "matched"},
		{"ssm", "OTEL_SERVICE_NAME", "matched"},
		{"ssm", "UNSET_KEY", "not seeded"},
		{"secret", "EXTRA_BLOB", "extra"},
		{"secret", "API_KEY", "matched"},
		{"secret", "MONGO_URI", "matched"},
	} {
		if got := rowStatus(t, rows, tc.kind, tc.key); got != tc.want {
			t.Errorf("%s %s status = %q, want %q", tc.kind, tc.key, got, tc.want)
		}
	}
}

func TestVerifyReportMissingSecretRows(t *testing.T) {
	smClient := &fakeSecrets{describeErr: &smithy.GenericAPIError{Code: "ResourceNotFoundException", Message: "not found"}}
	rows, err := reportAgainst(t, &fakeSSM{}, smClient)
	if err == nil || !strings.Contains(err.Error(), "does not exist on this plane") {
		t.Fatalf("err = %v, want the missing-secret finding", err)
	}
	for _, tc := range []struct{ kind, key string }{
		{"secret", "API_KEY"},
		{"secret", "MONGO_URI"},
		{"ssm", "PORT"},
	} {
		if got := rowStatus(t, rows, tc.kind, tc.key); got != "missing" {
			t.Errorf("%s %s status = %q, want missing", tc.kind, tc.key, got)
		}
	}
}

func TestForceDeleteToleratesMissingSecret(t *testing.T) {
	smClient := &fakeSecrets{deleteErr: &smithy.GenericAPIError{Code: "ResourceNotFoundException", Message: "gone"}}
	verifier := fixtureVerifier(cleanSSM(), smClient)
	backend := driver.Backend{Region: "ap-southeast-2"}

	notes, err := verifier.ForceDelete(context.Background(), "aws", backend, nil, "detectai/chats/secrets")
	if err != nil {
		t.Fatal(err)
	}
	if len(notes) != 1 || !strings.Contains(notes[0], "already gone") {
		t.Fatalf("notes = %v", notes)
	}
}
