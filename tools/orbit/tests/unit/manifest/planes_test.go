package manifest_test

import (
	"strings"
	"testing"

	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/manifest"
)

func TestUnknownPlaneRejected(t *testing.T) {
	path := writeManifest(t, t.TempDir(), "bad-plane.yaml", `version: 1
planes:
  aws: {}
schema:
  resources:
    atlas:
      planes: [awz]
      attributes:
        name: {type: string}
stacks: []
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
planes:
  floci: {}
  aws: {}
  dev: {}
schema:
  resources:
    atlas:
      planes: [aws]
      attributes:
        name: {type: string}
    queue:
      attributes:
        name: {type: string}
stacks:
  - name: infra
    slug: infra
    driver: terraform
    resources:
      - type: atlas
        name: mongo
      - type: queue
        name: events
`)
	m := loadOrFatal(t, path)
	stack := m.Stacks[0]

	for _, plane := range []string{"floci", "dev"} {
		if got := len(manifest.ResourcesForPlane(m, stack, plane)); got != 1 {
			t.Errorf("resources on %s = %d, want 1", plane, got)
		}
	}
	if got := len(manifest.ResourcesForPlane(m, stack, "aws")); got != 2 {
		t.Errorf("resources on aws = %d, want 2", got)
	}
}

func TestResourcesForPlaneWithoutFlags(t *testing.T) {
	path := writeManifest(t, t.TempDir(), "no-flags.yaml", `version: 1
planes:
  floci: {}
schema:
  resources:
    queue:
      attributes:
        name: {type: string}
stacks:
  - name: infra
    slug: infra
    driver: terraform
    resources:
      - type: queue
        name: events
`)
	m := loadOrFatal(t, path)
	if got := len(manifest.ResourcesForPlane(m, m.Stacks[0], "floci")); got != 1 {
		t.Errorf("unflagged resource was filtered out: %d", got)
	}
}
