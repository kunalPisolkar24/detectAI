package manifest_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/manifest"
)

func repositoryManifest(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		candidate := filepath.Join(dir, "orbit.yaml")
		if _, err := os.Stat(candidate); err == nil {
			return candidate
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("orbit.yaml not found above the test directory")
		}
		dir = parent
	}
}

func TestRepositoryManifestLoads(t *testing.T) {
	m, err := manifest.Load(repositoryManifest(t))
	if err != nil {
		t.Fatal(err)
	}
	if m.Version != 1 {
		t.Errorf("version = %d, want 1", m.Version)
	}

	want := []string{
		"infra", "observability", "chats", "document-parser", "inference",
		"payment-webhook", "users", "scheduler", "web", "workers",
	}
	got := make(map[string]bool, len(m.Stacks))
	for _, stack := range m.Stacks {
		got[stack.Name] = true
	}
	if len(got) != len(want) {
		t.Errorf("stacks = %d, want %d", len(got), len(want))
	}
	for _, name := range want {
		if !got[name] {
			t.Errorf("stack %q is missing from the catalog", name)
		}
	}
}

func TestRepositoryCatalogDetails(t *testing.T) {
	m, err := manifest.Load(repositoryManifest(t))
	if err != nil {
		t.Fatal(err)
	}

	stacks := make(map[string]manifest.Stack, len(m.Stacks))
	for _, stack := range m.Stacks {
		stacks[stack.Name] = stack
	}

	infra := m.ResourcesForStack("infra")
	if len(infra) != 5 {
		t.Fatalf("infra resources = %d, want 5", len(infra))
	}
	types := make(map[string]bool)
	for _, resource := range infra {
		types[resource.Type] = true
	}
	for _, resourceType := range []string{"sqs_queue", "elasticache_serverless", "mongodbatlas_cluster", "aurora_cluster"} {
		if !types[resourceType] {
			t.Errorf("infra is missing a %s resource", resourceType)
		}
	}
	for _, plane := range []string{"floci", "dev"} {
		if got := len(manifest.ResourcesForPlane(m, infra, plane)); got != 4 {
			t.Errorf("infra resources on %s = %d, want 4", plane, got)
		}
	}
	if got := len(manifest.ResourcesForPlane(m, infra, "aws")); got != 5 {
		t.Errorf("infra resources on aws = %d, want 5", got)
	}

	for _, component := range m.Components {
		if component.ID == "scheduler" {
			if len(component.DependsOn) != 1 || component.DependsOn[0] != "users" {
				t.Errorf("scheduler depends_on = %v, want [users]", component.DependsOn)
			}
			continue
		}
		if len(component.DependsOn) != 0 {
			t.Errorf("component %q declares dependencies", component.ID)
		}
	}

	for _, name := range []string{"web", "workers"} {
		if got := len(m.ResourcesForStack(name)); got != 0 {
			t.Errorf("in-progress stack %q already declares resources", name)
		}
	}
	for _, name := range []string{"chats", "document-parser", "inference", "payment-webhook", "users", "scheduler"} {
		if got := len(m.ResourcesForStack(name)); got != 2 {
			t.Errorf("service %q has %d resources, want 2", name, got)
		}
	}
	for _, name := range []string{
		"infra", "observability", "chats", "document-parser", "inference", "payment-webhook", "users", "scheduler",
	} {
		want := "detectai-" + name + "-seeder"
		if got := stacks[name].SeederRole; got != want {
			t.Errorf("%s seeder_role = %q, want %q", name, got, want)
		}
	}
	for _, name := range []string{"web", "workers"} {
		if stacks[name].SeederRole != "" {
			t.Errorf("in-progress stack %q declares a seeder role", name)
		}
	}
}

func TestRepositorySeederPolicies(t *testing.T) {
	m, err := manifest.Load(repositoryManifest(t))
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Defaults.SeederPolicy) != 1 || m.Defaults.SeederPolicy[0] != "state_bucket" {
		t.Fatalf("default seeder policy = %v, want [state_bucket]", m.Defaults.SeederPolicy)
	}

	stacks := make(map[string]manifest.Stack, len(m.Stacks))
	for _, stack := range m.Stacks {
		stacks[stack.Name] = stack
	}
	if got := stacks["infra"].SeederPolicy; len(got) != 1 || got[0] != "infra_fabric" {
		t.Errorf("infra seeder policy = %v, want [infra_fabric]", got)
	}
	for _, name := range []string{"chats", "document-parser", "inference", "payment-webhook", "users", "scheduler"} {
		if got := stacks[name].SeederPolicy; len(got) != 1 || got[0] != "service_secrets" {
			t.Errorf("%s seeder policy = %v, want [service_secrets]", name, got)
		}
	}
	for _, name := range []string{"observability", "web", "workers"} {
		if len(stacks[name].SeederPolicy) != 0 {
			t.Errorf("%s should not name a seeder policy", name)
		}
	}
}
