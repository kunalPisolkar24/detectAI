package values_test

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/manifest"
	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/values"
)

func TestParseFixture(t *testing.T) {
	file, err := os.Open(fixture("sample.env"))
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()

	parsed, err := values.Parse(file)
	if err != nil {
		t.Fatal(err)
	}
	cases := map[string]string{
		"AWS_REGION": "ap-southeast-2",
		"API_KEY":    "abcdefghijklmnop",
		"ENDPOINT":   "https://x/y?a=b",
		"SPACED":     "value with spaces",
		"DUPLICATE":  "first",
		"BLANK":      "",
	}
	for key, want := range cases {
		if got := parsed[key]; got != want {
			t.Errorf("%s = %q, want %q", key, got, want)
		}
	}
}

func TestParseRejectsDuplicateAndMalformed(t *testing.T) {
	for name, input := range map[string]string{
		"duplicate": "KEY=one\nKEY=two\n",
		"malformed": "API_KEY abc\n",
		"empty key": "=value\n",
	} {
		if _, err := values.Parse(strings.NewReader(input)); err == nil {
			t.Errorf("%s: expected error, got nil", name)
		}
	}
}

func TestParseExportQuotesAndHashInValue(t *testing.T) {
	parsed, err := values.Parse(strings.NewReader("export TOKEN=\"abc #123\"\nPLAIN=a#b\nSINGLE='x y'\n"))
	if err != nil {
		t.Fatal(err)
	}
	if parsed["TOKEN"] != "abc #123" {
		t.Errorf("TOKEN = %q, want quoted value preserved", parsed["TOKEN"])
	}
	if parsed["PLAIN"] != "a#b" {
		t.Errorf("PLAIN = %q, want a#b", parsed["PLAIN"])
	}
	if parsed["SINGLE"] != "x y" {
		t.Errorf("SINGLE = %q, want x y", parsed["SINGLE"])
	}
}

func TestEnvFileSourceResolvesFromManifestRoot(t *testing.T) {
	dir := t.TempDir()
	manifestPath := writeFile(t, dir, "orbit.yaml", `version: 1
project: detectai
layers:
  - name: secrets
    stacks:
      - name: svc
        slug: svc
        driver: terraform
        values: svc/.env
`)
	writeFile(t, dir, "svc/.env", "API_KEY=abcdefghijklmnop\n")

	m, err := manifest.Load(manifestPath)
	if err != nil {
		t.Fatal(err)
	}
	loaded, err := (values.EnvFileSource{}).Load(context.Background(), m.Stacks[0], values.LoadContext{
		Root:  m.Dir,
		Plane: "floci",
	})
	if err != nil {
		t.Fatal(err)
	}
	if loaded["API_KEY"] != "abcdefghijklmnop" {
		t.Errorf("loaded API_KEY = %q", loaded["API_KEY"])
	}
}

func TestMissingValuesFile(t *testing.T) {
	stack := manifest.Stack{Name: "svc", ValuesFile: "missing.env"}
	_, err := (values.EnvFileSource{}).Load(context.Background(), stack, values.LoadContext{Root: t.TempDir()})
	if !errors.Is(err, values.ErrMissingValues) {
		t.Errorf("error %q does not report missing values", err)
	}
	if !strings.Contains(err.Error(), "missing.env") {
		t.Errorf("error %q does not name the path", err)
	}
}

func TestResolverMergesSources(t *testing.T) {
	stack := manifest.Stack{Name: "svc", Slug: "svc"}
	resolver := values.Resolver{Sources: []values.ValueSource{
		values.SourceFunc(func(_ context.Context, _ manifest.Stack, _ values.LoadContext) (values.Values, error) {
			return values.Values{"API_KEY": "short"}, nil
		}),
		values.SourceFunc(func(_ context.Context, _ manifest.Stack, _ values.LoadContext) (values.Values, error) {
			return values.Values{"API_KEY": "abcdefghijklmnop"}, nil
		}),
	}}
	resolved, err := resolver.Resolve(context.Background(), stack, values.LoadContext{})
	if err != nil {
		t.Fatal(err)
	}
	if resolved["API_KEY"] != "abcdefghijklmnop" {
		t.Errorf("later source did not win: %q", resolved["API_KEY"])
	}
}
