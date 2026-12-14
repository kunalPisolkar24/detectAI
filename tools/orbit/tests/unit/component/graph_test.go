package component_test

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/component"
	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/manifest"
)

const catalog = `version: 1
project: detectai
planes:
  dev: {}
  aws: {}
schema:
  resources:
    aurora_cluster: {tf_module: aurora, tf_var: db_clusters}
    elasticache_serverless: {tf_module: elasticache, tf_var: cache_clusters}
    sqs_queue: {tf_module: queues, tf_var: queues}
    ssm_parameters:
      tf_var: ssm_parameters
      tf_var_shape: values
      attributes:
        keys: {type: list}
layers:
  - name: infra
    stacks:
      - name: infra
        slug: infra
        driver: terraform
    components:
      - id: db
        label: DB
        stack: infra
        resources:
          - {type: aurora_cluster, name: users}
        provides: [db_connection_urls]
      - id: cache
        label: Cache
        stack: infra
        resources:
          - {type: elasticache_serverless, name: cache}
        provides: [cache_endpoint_urls]
      - id: queue
        label: Queue
        stack: infra
        resources:
          - {type: sqs_queue, name: events}
        provides: [queue_urls]
  - name: secrets
    stacks:
      - name: chats
        slug: chats
        driver: terraform
      - name: payment-webhook
        slug: payment-webhook
        driver: terraform
    components:
      - id: chats-secrets
        label: Chats secrets
        stack: chats
        resources:
          - type: ssm_parameters
            name: /chats/
            attributes:
              keys: [DATABASE_URL, REDIS_ENDPOINT]
      - id: payment-webhook-secrets
        label: Payment webhook secrets
        stack: payment-webhook
        resources:
          - type: ssm_parameters
            name: /payment-webhook/
            attributes:
              keys: [QUEUE_URL]
  - name: deployment
    planes: [dev]
    components:
      - id: chats
        label: Chats
        stack: chats
        consumes:
          - {key: DATABASE_URL, stack: infra, output: db_connection_urls, item: users}
          - {key: REDIS_ENDPOINT, stack: infra, output: cache_endpoint_urls, item: cache}
      - id: payment-webhook
        label: Payment webhook
        stack: payment-webhook
        consumes:
          - {key: QUEUE_URL, stack: infra, output: queue_urls, item: events}
  - name: observability
    stacks:
      - name: observability
        slug: observability
        driver: terraform
    components:
      - id: observability
        label: Observability
        stack: observability
`

func loadCatalog(t *testing.T) *manifest.Manifest {
	t.Helper()
	path := filepath.Join(t.TempDir(), "orbit.yaml")
	if err := os.WriteFile(path, []byte(catalog), 0o600); err != nil {
		t.Fatal(err)
	}
	m, err := manifest.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func graph(t *testing.T) *component.Graph {
	t.Helper()
	return component.New(loadCatalog(t))
}

func componentByID(t *testing.T, m *manifest.Manifest, id string) manifest.Component {
	t.Helper()
	for _, component := range m.Components {
		if component.ID == id {
			return component
		}
	}
	t.Fatalf("component %q not found", id)
	return manifest.Component{}
}

func TestOnlyDeploymentLayerHasDependencies(t *testing.T) {
	g := graph(t)
	m := loadCatalog(t)
	for _, id := range []string{"db", "cache", "chats-secrets", "observability"} {
		if deps := g.Dependencies(componentByID(t, m, id)); len(deps) != 0 {
			t.Errorf("%s dependencies = %v, want none", id, deps)
		}
	}
}

func TestDeploymentDependenciesDerivedFromConsumes(t *testing.T) {
	g := graph(t)
	m := loadCatalog(t)
	got := g.Dependencies(componentByID(t, m, "chats"))
	want := []string{"cache", "db"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("chats dependencies = %v, want %v", got, want)
	}
	got = g.Dependencies(componentByID(t, m, "payment-webhook"))
	if !reflect.DeepEqual(got, []string{"queue"}) {
		t.Errorf("payment-webhook dependencies = %v, want [queue]", got)
	}
}

func TestExpandIncludesTransitiveDependencies(t *testing.T) {
	g := graph(t)
	got := g.Expand([]string{"chats"})
	want := []string{"cache", "chats", "db"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("expand = %v, want %v", got, want)
	}
}

func TestOrderGroupsByLayer(t *testing.T) {
	g := graph(t)
	ordered, err := g.Order([]string{"chats", "observability", "queue", "chats-secrets", "db", "cache"})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"cache", "db", "queue", "chats-secrets", "chats", "observability"}
	got := make([]string, 0, len(ordered))
	for _, item := range ordered {
		got = append(got, item.ID)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("order = %v, want %v", got, want)
	}
}

func TestOrderRejectsUnknownComponent(t *testing.T) {
	if _, err := graph(t).Order([]string{"missing"}); err == nil {
		t.Fatal("expected an error for an unknown component")
	}
}

func TestReverse(t *testing.T) {
	ordered := []manifest.Component{{ID: "a"}, {ID: "b"}, {ID: "c"}}
	reversed := component.Reverse(ordered)
	want := []string{"c", "b", "a"}
	for i := range want {
		if reversed[i].ID != want[i] {
			t.Errorf("reverse[%d] = %q, want %q", i, reversed[i].ID, want[i])
		}
	}
}
