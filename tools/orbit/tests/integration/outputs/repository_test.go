package outputs_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/manifest"
	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/outputs"
	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/values"
)

func repositoryManifest(t *testing.T) *manifest.Manifest {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	var path string
	for {
		candidate := filepath.Join(dir, "orbit.yaml")
		if _, err := os.Stat(candidate); err == nil {
			path = candidate
			break
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("orbit.yaml not found above the test directory")
		}
		dir = parent
	}
	m, err := manifest.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func stackNamed(t *testing.T, m *manifest.Manifest, name string) manifest.Stack {
	t.Helper()
	for _, stack := range m.Stacks {
		if stack.Name == name {
			return stack
		}
	}
	t.Fatalf("stack %q is missing from the catalog", name)
	return manifest.Stack{}
}

func TestRepositoryStaticOutputs(t *testing.T) {
	m := repositoryManifest(t)
	provider := outputs.Static{Manifest: m}

	for _, tc := range []struct {
		output string
		item   string
		want   string
	}{
		{"queue_urls", "payment_events.fifo", "http://localhost:9324/000000000000/payment_events.fifo"},
		{"cache_endpoint_urls", "detectai-dev-cache", "redis://localhost:6379"},
	} {
		value, found, err := provider.Lookup(context.Background(), "dev", "infra", tc.output, tc.item)
		if err != nil {
			t.Fatal(err)
		}
		if !found || value != tc.want {
			t.Errorf("%s.%s = %q, %t; want %q", tc.output, tc.item, value, found, tc.want)
		}
	}
}

func TestRepositoryBindingResolvesOnDev(t *testing.T) {
	m := repositoryManifest(t)
	source := values.BindingSource{Manifest: m, Provider: outputs.Static{Manifest: m}}

	got, err := source.Load(context.Background(), stackNamed(t, m, "payment-webhook"), values.LoadContext{Plane: "dev"})
	if err != nil {
		t.Fatal(err)
	}
	want := "http://localhost:9324/000000000000/payment_events.fifo"
	if got["QUEUE_URL"] != want {
		t.Errorf("QUEUE_URL = %q, want %q", got["QUEUE_URL"], want)
	}
}

func TestRepositoryBindingReportsUndeclaredOutput(t *testing.T) {
	m := repositoryManifest(t)
	source := values.BindingSource{Manifest: m, Provider: outputs.Static{Manifest: m}}

	_, err := source.Load(context.Background(), stackNamed(t, m, "chats"), values.LoadContext{Plane: "dev"})
	if err == nil {
		t.Fatal("expected an error: chats consumes atlas_connection_uris, which dev does not declare")
	}
}
