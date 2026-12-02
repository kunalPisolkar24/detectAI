package component_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/component"
	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/manifest"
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

func TestRepositoryComponentCatalog(t *testing.T) {
	m := repositoryManifest(t)
	if len(m.Components) != 13 {
		t.Fatalf("components = %d, want 13", len(m.Components))
	}
	ids := map[string]bool{}
	layers := map[string]int{}
	for _, item := range m.Components {
		if ids[item.ID] {
			t.Errorf("duplicate component %q", item.ID)
		}
		ids[item.ID] = true
		layers[item.Layer]++
	}
	for layer, want := range map[string]int{"infra": 4, "secrets": 4, "deployment": 4, "observability": 1} {
		if layers[layer] != want {
			t.Errorf("%s components = %d, want %d", layer, layers[layer], want)
		}
	}
	for _, id := range []string{"users", "web", "workers"} {
		if ids[id] {
			t.Errorf("out-of-scope component %q is declared", id)
		}
	}
}

func TestRepositoryComposeFilesExist(t *testing.T) {
	m := repositoryManifest(t)
	for _, item := range m.Components {
		if item.Compose == "" {
			continue
		}
		path := filepath.Join(m.Dir, item.Compose)
		if _, err := os.Stat(path); err != nil {
			t.Errorf("component %q compose file is missing: %s", item.ID, path)
		}
	}
}

func TestRepositoryDeploymentDependenciesResolve(t *testing.T) {
	m := repositoryManifest(t)
	g := component.New(m)
	for _, item := range m.Components {
		if item.Layer != "deployment" {
			continue
		}
		for _, dependency := range g.Dependencies(item) {
			found := false
			for _, candidate := range m.Components {
				if candidate.ID == dependency {
					found = true
				}
			}
			if !found {
				t.Errorf("component %q depends on unknown %q", item.ID, dependency)
			}
		}
	}
}
