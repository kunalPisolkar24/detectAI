package preflight_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/manifest"
	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/preflight"
	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/values"
)

type fakeResolver struct {
	id        string
	name      string
	err       error
	calls     int
	key       string
	region    string
	accountID string
}

func (f *fakeResolver) ResolveAccount(_ context.Context, apiKey, region, accountID string) (string, string, error) {
	f.calls++
	f.key = apiKey
	f.region = region
	f.accountID = accountID
	id := f.id
	if id == "" {
		id = accountID
	}
	return id, f.name, f.err
}

func observabilityStack() manifest.Stack {
	return manifest.Stack{Name: "observability", Slug: "observability", ValuesFile: "observability/envs/.env"}
}

func writeEnv(t *testing.T, root, content string) {
	t.Helper()
	path := filepath.Join(root, "observability", "envs", ".env")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestObservabilityPassesWithNote(t *testing.T) {
	root := t.TempDir()
	writeEnv(t, root, "NEW_RELIC_API_KEY=NRAK-real\nNEW_RELIC_ACCOUNT_ID=123456\n")
	resolver := &fakeResolver{id: "123456", name: "detectai-eu"}
	checker := &preflight.Checker{Client: resolver, Root: root, Sources: values.EnvFileSource{}}

	notes, err := checker.Check(context.Background(), []manifest.Stack{observabilityStack()}, "floci", "123456789012")
	if err != nil {
		t.Fatal(err)
	}
	if len(notes) != 1 || notes[0] != "newrelic: account 123456 (detectai-eu)" {
		t.Fatalf("notes = %v", notes)
	}
	if resolver.calls != 1 || resolver.key != "NRAK-real" || resolver.accountID != "123456" {
		t.Errorf("resolver calls = %d, key = %q, account = %q", resolver.calls, resolver.key, resolver.accountID)
	}
}

func TestShellCredentialsWinOverFile(t *testing.T) {
	root := t.TempDir()
	writeEnv(t, root, "NEW_RELIC_API_KEY=NRAK-file\nNEW_RELIC_ACCOUNT_ID=123456\n")
	t.Setenv("NEW_RELIC_API_KEY", "NRAK-shell")
	resolver := &fakeResolver{name: "detectai-eu"}
	checker := &preflight.Checker{Client: resolver, Root: root, Sources: values.EnvFileSource{}}

	if _, err := checker.Check(context.Background(), []manifest.Stack{observabilityStack()}, "floci", "123456789012"); err != nil {
		t.Fatal(err)
	}
	if resolver.key != "NRAK-shell" {
		t.Errorf("key = %q, want the shell export to win", resolver.key)
	}
}

func TestInvalidRegionFails(t *testing.T) {
	root := t.TempDir()
	writeEnv(t, root, "NEW_RELIC_API_KEY=NRAK-real\nNEW_RELIC_REGION=APAC\n")
	resolver := &fakeResolver{}
	checker := &preflight.Checker{Client: resolver, Root: root, Sources: values.EnvFileSource{}}
	_, err := checker.Check(context.Background(), []manifest.Stack{observabilityStack()}, "floci", "123456789012")
	if err == nil || !strings.Contains(err.Error(), "NEW_RELIC_REGION") {
		t.Fatalf("err = %v", err)
	}
	if resolver.calls != 0 {
		t.Errorf("resolver should not be called: %d", resolver.calls)
	}
}

func TestNonObservabilityStacksAreSkipped(t *testing.T) {
	resolver := &fakeResolver{}
	checker := &preflight.Checker{Client: resolver, Root: t.TempDir()}

	notes, err := checker.Check(context.Background(), []manifest.Stack{{Name: "infra", Slug: "infra"}}, "aws", "123456789012")
	if err != nil || len(notes) != 0 {
		t.Fatalf("notes = %v, err = %v", notes, err)
	}
	if resolver.calls != 0 {
		t.Errorf("resolver should not be called: %d", resolver.calls)
	}
}

func TestMissingValuesFileFails(t *testing.T) {
	checker := &preflight.Checker{Client: &fakeResolver{}, Root: t.TempDir(), Sources: values.EnvFileSource{}}
	_, err := checker.Check(context.Background(), []manifest.Stack{observabilityStack()}, "floci", "123456789012")
	if err == nil || !strings.Contains(err.Error(), "values file is missing") {
		t.Fatalf("err = %v", err)
	}
}

func TestMissingAndIngestShapedKeysFail(t *testing.T) {
	for _, tc := range []struct {
		name    string
		content string
		want    string
	}{
		{"missing", "NEW_RELIC_REGION=EU\n", "NEW_RELIC_API_KEY is required"},
		{"ingest", "NEW_RELIC_API_KEY=eu01xx license key\n", "must be a New Relic user API key"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			writeEnv(t, root, tc.content)
			resolver := &fakeResolver{}
			checker := &preflight.Checker{Client: resolver, Root: root, Sources: values.EnvFileSource{}}
			_, err := checker.Check(context.Background(), []manifest.Stack{observabilityStack()}, "floci", "123456789012")
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want %q", err, tc.want)
			}
			if resolver.calls != 0 {
				t.Errorf("resolver should not be called: %d", resolver.calls)
			}
		})
	}
}

func TestResolverErrorAndAccountMismatchFail(t *testing.T) {
	root := t.TempDir()
	writeEnv(t, root, "NEW_RELIC_API_KEY=NRAK-real\nNEW_RELIC_ACCOUNT_ID=999999\n")

	checker := &preflight.Checker{Client: &fakeResolver{err: errors.New("denied")}, Root: root, Sources: values.EnvFileSource{}}
	_, err := checker.Check(context.Background(), []manifest.Stack{observabilityStack()}, "floci", "123456789012")
	if err == nil || !strings.Contains(err.Error(), "denied") {
		t.Fatalf("resolver err = %v", err)
	}

	checker = &preflight.Checker{Client: &fakeResolver{id: "123456", name: "detectai-eu"}, Root: root, Sources: values.EnvFileSource{}}
	_, err = checker.Check(context.Background(), []manifest.Stack{observabilityStack()}, "floci", "123456789012")
	if err == nil || !strings.Contains(err.Error(), "does not match") {
		t.Fatalf("mismatch err = %v", err)
	}
}
