package outputs_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/manifest"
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

type fixedProvider struct {
	value string
	found bool
}

func (p fixedProvider) Lookup(context.Context, string, string, string, string, string) (string, bool, error) {
	return p.value, p.found, nil
}

func TestRepositoryBindingsAreSkippedOnDev(t *testing.T) {
	m := repositoryManifest(t)
	source := values.BindingSource{Manifest: m, Provider: fixedProvider{value: "unused", found: true}}

	for _, name := range []string{"payment-webhook", "chats"} {
		got, err := source.Load(context.Background(), stackNamed(t, m, name), values.LoadContext{Plane: "dev"})
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != 0 {
			t.Errorf("%s dev bindings = %v, want none", name, got)
		}
	}
}

func TestRepositoryBindingResolvesOnAws(t *testing.T) {
	m := repositoryManifest(t)
	const want = "https://sqs.example/payment_events.fifo"
	source := values.BindingSource{Manifest: m, Provider: fixedProvider{value: want, found: true}}

	got, err := source.Load(context.Background(), stackNamed(t, m, "payment-webhook"), values.LoadContext{Plane: "aws"})
	if err != nil {
		t.Fatal(err)
	}
	if got["QUEUE_URL"] != want {
		t.Errorf("QUEUE_URL = %q, want %q", got["QUEUE_URL"], want)
	}
}
