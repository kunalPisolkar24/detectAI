package manifest_test

import (
	"strings"
	"testing"

	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/manifest"
)

func TestUnknownPlaneRejected(t *testing.T) {
	path := writeManifest(t, t.TempDir(), "bad-plane.yaml", `version: 1
project: detectai
planes:
  aws: {}
schema:
  resources:
    atlas:
      planes: [awz]
      attributes:
        name: {type: string}
layers: []
`)
	_, err := manifest.Load(path)
	if err == nil {
		t.Fatal("expected an undeclared plane to fail validation")
	}
	if !strings.Contains(err.Error(), "not a declared plane") {
		t.Errorf("error %q does not report the unknown plane", err)
	}
}

func TestResourcesForPlane(t *testing.T) {
	path := writeManifest(t, t.TempDir(), "planes.yaml", `version: 1
project: detectai
planes:
  floci: {}
  aws: {}
  dev: {}
schema:
  resources:
    atlas:
      planes: [aws]
      tf_module: atlas
      tf_var: atlas_clusters
      attributes:
        name: {type: string}
    queue:
      tf_module: queues
      tf_var: queues
      attributes:
        name: {type: string}
layers:
  - name: infra
    stacks:
      - name: infra
        slug: infra
        driver: terraform
    components:
      - id: fabric
        stack: infra
        resources:
          - type: atlas
            name: mongo
          - type: queue
            name: events
`)
	m := loadOrFatal(t, path)
	resources := m.ResourcesForStack("infra")

	for _, plane := range []string{"floci", "dev"} {
		if got := len(manifest.ResourcesForPlane(m, resources, plane)); got != 1 {
			t.Errorf("resources on %s = %d, want 1", plane, got)
		}
	}
	if got := len(manifest.ResourcesForPlane(m, resources, "aws")); got != 2 {
		t.Errorf("resources on aws = %d, want 2", got)
	}
}

func TestResourcesForPlaneWithoutFlags(t *testing.T) {
	path := writeManifest(t, t.TempDir(), "no-flags.yaml", `version: 1
project: detectai
planes:
  floci: {}
schema:
  resources:
    queue:
      tf_module: queues
      tf_var: queues
      attributes:
        name: {type: string}
layers:
  - name: infra
    stacks:
      - name: infra
        slug: infra
        driver: terraform
    components:
      - id: fabric
        stack: infra
        resources:
          - type: queue
            name: events
`)
	m := loadOrFatal(t, path)
	if got := len(manifest.ResourcesForPlane(m, m.ResourcesForStack("infra"), "floci")); got != 1 {
		t.Errorf("unflagged resource was filtered out: %d", got)
	}
}
