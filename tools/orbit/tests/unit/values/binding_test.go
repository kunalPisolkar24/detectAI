package values_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/manifest"
	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/values"
)

type bindingProvider struct {
	value string
	found bool
	err   error
	calls []string
}

func (p *bindingProvider) Lookup(_ context.Context, plane, account, stack, output, item string) (string, bool, error) {
	p.calls = append(p.calls, strings.Join([]string{plane, account, stack, output, item}, "/"))
	return p.value, p.found, p.err
}

func consumingCatalog() (*manifest.Manifest, manifest.Stack) {
	stack := manifest.Stack{Name: "chats"}
	m := &manifest.Manifest{
		Components: []manifest.Component{{
			ID:    "chats",
			Stack: "chats",
			Consumes: []manifest.Binding{
				{Key: "MONGO_URI", Stack: "infra", Output: "atlas_connection_uris", Item: "detectai-dev-mongo"},
			},
		}},
	}
	return m, stack
}

func TestBindingSourceLoads(t *testing.T) {
	provider := &bindingProvider{value: "mongodb+srv://example", found: true}
	m, stack := consumingCatalog()
	source := values.BindingSource{Manifest: m, Provider: provider}

	got, err := source.Load(context.Background(), stack, values.LoadContext{Plane: "aws", Account: "123456789012"})
	if err != nil {
		t.Fatal(err)
	}
	if got["MONGO_URI"] != "mongodb+srv://example" {
		t.Fatalf("values = %v", got)
	}
	want := []string{"aws/123456789012/infra/atlas_connection_uris/detectai-dev-mongo"}
	if len(provider.calls) != 1 || provider.calls[0] != want[0] {
		t.Errorf("calls = %v, want %v", provider.calls, want)
	}
}

func TestBindingSourceMissing(t *testing.T) {
	m, stack := consumingCatalog()
	source := values.BindingSource{Manifest: m, Provider: &bindingProvider{}}

	_, err := source.Load(context.Background(), stack, values.LoadContext{Plane: "aws"})
	if err == nil {
		t.Fatal("expected an error")
	}
	for _, want := range []string{"MONGO_URI", "atlas_connection_uris.detectai-dev-mongo", "apply infra first"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("err = %q, want it to contain %q", err, want)
		}
	}
}

func optionalCatalog(t *testing.T, envContent string) (*manifest.Manifest, manifest.Stack) {
	t.Helper()
	m, stack := consumingCatalog()
	m.Components[0].Consumes[0].Optional = true
	dir := t.TempDir()
	path := filepath.Join(dir, "chats.env")
	if err := os.WriteFile(path, []byte(envContent), 0o600); err != nil {
		t.Fatal(err)
	}
	stack.ValuesFile = path
	return m, stack
}

func TestBindingSourceOptionalFallsBackToEnv(t *testing.T) {
	m, stack := optionalCatalog(t, "MONGO_URI=mongodb://from-env\nOTHER=kept\n")
	source := values.BindingSource{Manifest: m, Provider: &bindingProvider{}}

	got, err := source.Load(context.Background(), stack, values.LoadContext{Plane: "floci"})
	if err != nil {
		t.Fatal(err)
	}
	if got["MONGO_URI"] != "mongodb://from-env" {
		t.Errorf("MONGO_URI = %q, want the env file fallback", got["MONGO_URI"])
	}
}

func TestBindingSourceOptionalInfraWins(t *testing.T) {
	m, stack := optionalCatalog(t, "MONGO_URI=mongodb://from-env\n")
	provider := &bindingProvider{value: "mongodb+srv://from-infra", found: true}
	source := values.BindingSource{Manifest: m, Provider: provider}

	got, err := source.Load(context.Background(), stack, values.LoadContext{Plane: "aws"})
	if err != nil {
		t.Fatal(err)
	}
	if got["MONGO_URI"] != "mongodb+srv://from-infra" {
		t.Errorf("MONGO_URI = %q, want the infra output to win", got["MONGO_URI"])
	}
}

func TestBindingSourceOptionalMissingEverywhere(t *testing.T) {
	m, stack := optionalCatalog(t, "OTHER=kept\n")
	source := values.BindingSource{Manifest: m, Provider: &bindingProvider{}}

	_, err := source.Load(context.Background(), stack, values.LoadContext{Plane: "floci"})
	if err == nil {
		t.Fatal("expected an error")
	}
	for _, want := range []string{"binding MONGO_URI", "unavailable and no value is set in the env file", "apply infra first or set MONGO_URI in the env file"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("err = %q, want it to contain %q", err, want)
		}
	}
}

func TestBindingSourceProviderError(t *testing.T) {
	want := errors.New("boom")
	m, stack := consumingCatalog()
	source := values.BindingSource{Manifest: m, Provider: &bindingProvider{err: want}}

	_, err := source.Load(context.Background(), stack, values.LoadContext{Plane: "aws"})
	if !errors.Is(err, want) {
		t.Fatalf("err = %v, want %v", err, want)
	}
	if !strings.Contains(err.Error(), "binding MONGO_URI") {
		t.Errorf("err = %q, want binding context", err)
	}
}

func TestBindingSourceSkipsDev(t *testing.T) {
	provider := &bindingProvider{err: errors.New("must not be called")}
	m, stack := consumingCatalog()
	source := values.BindingSource{Manifest: m, Provider: provider}

	got, err := source.Load(context.Background(), stack, values.LoadContext{Plane: "dev"})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 0 {
		t.Errorf("values = %v, want none", got)
	}
	if len(provider.calls) != 0 {
		t.Errorf("provider calls = %v, want none", provider.calls)
	}
}

func TestBindingSourceNoBindings(t *testing.T) {
	m, _ := consumingCatalog()
	source := values.BindingSource{Manifest: m, Provider: &bindingProvider{}}

	got, err := source.Load(context.Background(), manifest.Stack{Name: "infra"}, values.LoadContext{Plane: "dev"})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 0 {
		t.Errorf("values = %v, want empty", got)
	}
}

func TestBindingSourceOverridesEarlierSource(t *testing.T) {
	provider := &bindingProvider{value: "from-infra", found: true}
	m, stack := consumingCatalog()
	resolver := values.Resolver{Sources: []values.ValueSource{
		values.SourceFunc(func(context.Context, manifest.Stack, values.LoadContext) (values.Values, error) {
			return values.Values{"MONGO_URI": "from-env", "OTHER": "kept"}, nil
		}),
		values.BindingSource{Manifest: m, Provider: provider},
	}}

	got, err := resolver.Resolve(context.Background(), stack, values.LoadContext{Plane: "aws"})
	if err != nil {
		t.Fatal(err)
	}
	if got["MONGO_URI"] != "from-infra" {
		t.Errorf("MONGO_URI = %q, want from-infra", got["MONGO_URI"])
	}
	if got["OTHER"] != "kept" {
		t.Errorf("OTHER = %q, want kept", got["OTHER"])
	}
}
