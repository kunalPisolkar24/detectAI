package engine_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/carrier"
	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/driver"
	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/engine"
	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/manifest"
	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/plan"
	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/secretsverify"
	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/state"
	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/values"
)

const catalog = `version: 1
project: detectai
planes:
  aws: {}
  floci: {endpoint: http://localhost:4566}
  dev: {}
defaults:
  region: ap-southeast-2
schema:
  resources:
    ssm_parameters:
      tf_var: ssm_parameters
      tf_var_shape: values
      attributes:
        keys: {type: list}
    sqs_queue:
      tf_module: queues
      tf_var: queues
      attributes:
        name: {type: string, required: true}
layers:
  - name: infra
    defaults:
      inject:
        - {var: TF_VAR_service_slug, manifest: slug}
    stacks:
      - name: infra
        slug: infra
        driver: terraform
    components:
      - id: queue
        label: Queue
        stack: infra
        resources:
          - {type: sqs_queue, name: q}
        provides: [queue_urls]
        compose: infra/docker/elasticmq/compose.yml
  - name: secrets
    stacks:
      - name: webhook
        slug: webhook
        driver: terraform
      - name: api
        slug: api
        driver: terraform
    components:
      - id: api-secrets
        label: API secrets
        stack: api
        resources:
          - type: ssm_parameters
            name: /api/
            attributes:
              keys: [QUEUE_URL]
  - name: deployment
    planes: [dev]
    components:
      - id: webhook-deploy
        label: Webhook
        stack: api
        depends_on: [queue]
        compose: services/webhook/infra/compose.yml
        consumes:
          - {key: QUEUE_URL, stack: infra, output: queue_urls, item: q}
`

const devCatalog = `version: 1
project: detectai
planes:
  aws: {}
  floci: {endpoint: http://localhost:4566}
  dev: {}
defaults:
  region: ap-southeast-2
schema:
  resources:
    ssm_parameters:
      tf_var: ssm_parameters
      tf_var_shape: values
      attributes:
        keys: {type: list}
    sqs_queue:
      tf_module: queues
      tf_var: queues
      attributes:
        name: {type: string, required: true}
layers:
  - name: infra
    stacks:
      - name: infra
        slug: infra
        driver: terraform
    components:
      - id: cache
        label: Cache
        stack: infra
        provides: [cache_endpoint_urls]
        compose: infra/docker/redis/compose.yml
      - id: mongo
        label: Mongo
        stack: infra
        provides: [mongo_urls]
        compose: infra/docker/mongo/compose.yml
      - id: queue
        label: Queue
        stack: infra
        resources:
          - {type: sqs_queue, name: q}
        provides: [queue_urls]
        compose: infra/docker/elasticmq/compose.yml
  - name: deployment
    planes: [dev]
    stacks:
      - name: svc
        slug: svc
        driver: terraform
    components:
      - id: app
        label: App
        stack: svc
        depends_on: [mongo, cache]
        compose: services/app/compose.yml
      - id: consumer
        label: Consumer
        stack: svc
        resources:
          - type: ssm_parameters
            name: /svc/
            attributes:
              keys: [QUEUE_URL]
        compose: services/consumer/compose.yml
        consumes:
          - {key: QUEUE_URL, stack: infra, output: queue_urls, item: q}
`

const flociComposeCatalog = `version: 1
project: detectai
planes:
  aws: {}
  floci: {endpoint: http://localhost:4566}
  dev: {}
defaults:
  region: ap-southeast-2
schema:
  resources:
    sqs_queue:
      tf_module: queues
      tf_var: queues
      attributes:
        name: {type: string, required: true}
    elasticache_serverless:
      tf_module: elasticache
      tf_var: cache_clusters
      attributes:
        name: {type: string, required: true}
    mongodbatlas_cluster:
      planes: [aws]
      tf_module: atlas
      tf_var: atlas_clusters
      attributes:
        name: {type: string, required: true}
layers:
  - name: infra
    stacks:
      - name: infra
        slug: infra
        driver: terraform
    components:
      - id: queue
        label: Queue
        stack: infra
        resources:
          - {type: sqs_queue, name: q}
        provides: [queue_urls]
        compose: infra/docker/elasticmq/compose.yml
      - id: cache
        label: Cache
        stack: infra
        resources:
          - {type: elasticache_serverless, name: c}
        provides: [cache_endpoint_urls]
      - id: mongo
        label: Mongo
        stack: infra
        resources:
          - {type: mongodbatlas_cluster, name: detectai-dev-mongo}
        provides: [atlas_connection_uris]
        compose: infra/docker/mongo/compose.yml
`

const parallelCatalog = `version: 1
project: detectai
planes:
  aws: {}
  floci: {endpoint: http://localhost:4566}
  dev: {}
defaults:
  region: ap-southeast-2
schema:
  resources:
    ssm_parameters:
      tf_var: ssm_parameters
      tf_var_shape: values
      attributes:
        keys: {type: list}
    sqs_queue:
      tf_module: queues
      tf_var: queues
      attributes:
        name: {type: string, required: true}
layers:
  - name: infra
    stacks:
      - name: infra
        slug: infra
        driver: terraform
    components:
      - id: queue
        label: Queue
        stack: infra
        resources:
          - {type: sqs_queue, name: q}
        provides: [queue_urls]
  - name: secrets
    stacks:
      - name: svc-a
        slug: svc-a
        driver: terraform
      - name: svc-b
        slug: svc-b
        driver: terraform
      - name: svc-c
        slug: svc-c
        driver: terraform
    components:
      - id: a-secrets
        label: A secrets
        stack: svc-a
        resources:
          - type: ssm_parameters
            name: /svc-a/
            attributes:
              keys: [PORT]
      - id: b-secrets
        label: B secrets
        stack: svc-b
        resources:
          - type: ssm_parameters
            name: /svc-b/
            attributes:
              keys: [PORT]
      - id: c-secrets
        label: C secrets
        stack: svc-c
        resources:
          - type: ssm_parameters
            name: /svc-c/
            attributes:
              keys: [PORT]
  - name: observability
    stacks:
      - name: observability
        slug: observability
        driver: terraform
    components:
      - id: obs
        label: Observability
        stack: observability
        resources:
          - type: ssm_parameters
            name: /obs/
            attributes:
              keys: [PORT]
`

const ruleCatalog = `version: 1
project: detectai
planes:
  aws: {}
defaults:
  region: ap-southeast-2
schema:
  resources:
    ssm_parameters:
      tf_var: ssm_parameters
      tf_var_shape: values
      attributes:
        keys: {type: list}
layers:
  - name: secrets
    stacks:
      - name: api
        slug: api
        driver: terraform
    components:
      - id: api-secrets
        label: API secrets
        stack: api
        resources:
          - type: ssm_parameters
            name: /api/
            attributes:
              keys: [QUEUE_URL]
        rules:
          - {kind: min_length, key: QUEUE_URL, value: 16}
`

const sharedStackCatalog = `version: 1
project: detectai
planes:
  aws: {}
  dev: {}
schema:
  resources:
    ssm_parameters:
      tf_var: ssm_parameters
      tf_var_shape: values
      attributes:
        keys: {type: list}
layers:
  - name: secrets
    stacks:
      - name: chats
        slug: chats
        driver: terraform
    components:
      - id: chats-secrets
        label: Chats secrets
        stack: chats
        resources:
          - type: ssm_parameters
            name: /chats/
            attributes:
              keys: [MONGO_URI]
  - name: deployment
    planes: [dev]
    components:
      - id: chats
        label: Chats
        stack: chats
`

func emptySource(_ context.Context, _ manifest.Stack, _ values.LoadContext) (values.Values, error) {
	// Declared keys in the fixture catalogs; required keys must be
	// present for inject completeness to pass.
	return values.Values{
		"QUEUE_URL": "https://sqs.example/queue",
		"PORT":      "8080",
		"MONGO_URI": "mongodb://example",
		"API_KEY":   "fixture-key",
	}, nil
}

const targetsCatalog = `version: 1
project: detectai
planes: {aws: {}}
defaults:
  region: ap-southeast-2
schema:
  resources:
    aurora_cluster:
      tf_module: aurora
      tf_var: db_clusters
      attributes:
        name: {type: string, required: true}
    elasticache_serverless:
      tf_module: elasticache
      tf_var: cache_clusters
      attributes:
        name: {type: string, required: true}
layers:
  - name: infra
    stacks:
      - {name: infra, slug: infra, driver: terraform}
    components:
      - id: db
        stack: infra
        resources: [{type: aurora_cluster, name: users}]
      - id: cache
        stack: infra
        resources: [{type: elasticache_serverless, name: cache}]
`

func selectComponents(t *testing.T, m *manifest.Manifest, ids ...string) []manifest.Component {
	t.Helper()
	var selected []manifest.Component
	for _, id := range ids {
		found := false
		for _, component := range m.Components {
			if component.ID == id {
				selected = append(selected, component)
				found = true
			}
		}
		if !found {
			t.Fatalf("component %q not found", id)
		}
	}
	return selected
}

func runner(m *manifest.Manifest, source values.ValueSource, d driver.Driver) *engine.Runner {
	return &engine.Runner{
		Manifest:    m,
		Resolver:    &values.Resolver{Sources: []values.ValueSource{source}},
		Driver:      d,
		Compose:     &fakeCompose{},
		Credentials: carrier.Basic{},
		Ensurer:     &fakeEnsurer{},
		Store:       &fakeStore{},
		Approver:    &fakeApprover{},
		Guard:       &fakeGuard{},
	}
}

func statusOf(results []engine.Result, component string) string {
	for _, result := range results {
		if result.Component == component {
			return result.Status
		}
	}
	return ""
}

func resultIndex(results []engine.Result, component string) int {
	for i, result := range results {
		if result.Component == component {
			return i
		}
	}
	return -1
}

func TestRunOrdersByLayerAndDependencies(t *testing.T) {
	m := loadManifest(t, catalog)
	d := &fakeDriver{}
	results, err := runner(m, values.SourceFunc(emptySource), d).Run(
		context.Background(), m.Components, "aws", "apply", "123",
	)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"infra", "infra", "api", "api"}
	got := calledStacks(d)
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("calls = %v, want %v", got, want)
		}
	}
	if len(results) != 3 {
		t.Fatalf("results = %d, want 3", len(results))
	}
	if results[0].Status != "applied" || results[1].Status != "applied" {
		t.Errorf("infra and secrets should be applied: %+v", results)
	}
	if results[2].Status != "skipped" {
		t.Errorf("deployment should be skipped on aws: %+v", results[2])
	}
}

func TestMissingValuesStopsDependents(t *testing.T) {
	m := loadManifest(t, catalog)
	source := values.SourceFunc(func(_ context.Context, stack manifest.Stack, _ values.LoadContext) (values.Values, error) {
		if stack.Name == "api" {
			return nil, fmt.Errorf("%w: api/.env", values.ErrMissingValues)
		}
		return values.Values{}, nil
	})
	d := &fakeDriver{}
	results, err := runner(m, source, d).Run(context.Background(), m.Components, "aws", "plan", "123")
	if err != nil {
		t.Fatal(err)
	}
	// The api stack's missing values skip api-secrets; that failure must
	// stop the dependent deployment level instead of letting it run.
	if len(results) != 3 {
		t.Fatalf("results = %d, want 3 (dependent reported skipped): %+v", len(results), results)
	}
	if statusOf(results, "api-secrets") != "skipped" {
		t.Errorf("api-secrets should be skipped: %s", statusOf(results, "api-secrets"))
	}
	if statusOf(results, "queue") != "planned" {
		t.Errorf("queue should still plan: %+v", results)
	}
	if statusOf(results, "webhook-deploy") != "skipped" {
		t.Errorf("webhook-deploy must be reported skipped after a values failure: %+v", results)
	}
	if len(d.calls) != 1 {
		t.Errorf("driver calls = %d, want 1", len(d.calls))
	}
}

func TestInvalidValuesSkipComponent(t *testing.T) {
	m := loadManifest(t, ruleCatalog)
	source := values.SourceFunc(func(_ context.Context, _ manifest.Stack, _ values.LoadContext) (values.Values, error) {
		return values.Values{"QUEUE_URL": "short"}, nil
	})
	d := &fakeDriver{}
	results, err := runner(m, source, d).Run(context.Background(), m.Components, "aws", "apply", "123")
	if err != nil {
		t.Fatal(err)
	}
	if statusOf(results, "api-secrets") != "skipped" {
		t.Errorf("api-secrets status = %s, want skipped", statusOf(results, "api-secrets"))
	}
	if results[0].Err == nil {
		t.Error("skipped component should carry the validation error")
	}
	if len(d.calls) != 0 {
		t.Errorf("driver should not run: %v", d.calls)
	}
}

func TestDestroyReversesOrder(t *testing.T) {
	m := loadManifest(t, catalog)
	d := &fakeDriver{}
	results, err := runner(m, values.SourceFunc(emptySource), d).Run(
		context.Background(), m.Components, "aws", "destroy", "123",
	)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"webhook-deploy", "api-secrets", "queue"}
	if len(results) != len(want) {
		t.Fatalf("results = %d, want %d", len(results), len(want))
	}
	for i := range want {
		if results[i].Component != want[i] {
			t.Errorf("result[%d] = %q, want %q", i, results[i].Component, want[i])
		}
	}
}

func TestFlociCredentialOverlay(t *testing.T) {
	m := loadManifest(t, catalog)
	d := &fakeDriver{}
	if _, err := runner(m, values.SourceFunc(emptySource), d).Run(
		context.Background(), m.Components, "floci", "plan", "000000000000",
	); err != nil {
		t.Fatal(err)
	}
	if d.calls[0].env["AWS_ACCESS_KEY_ID"] != "test" {
		t.Errorf("floci credentials were not injected: %v", d.calls[0].env)
	}
}

func TestDeploymentSkippedOutsideDev(t *testing.T) {
	m := loadManifest(t, catalog)
	d := &fakeDriver{}
	results, err := runner(m, values.SourceFunc(emptySource), d).Run(
		context.Background(), m.Components, "aws", "apply", "123",
	)
	if err != nil {
		t.Fatal(err)
	}
	if statusOf(results, "webhook-deploy") != "skipped" {
		t.Errorf("deployment status = %s, want skipped", statusOf(results, "webhook-deploy"))
	}
}

func TestDeploymentSharingStackReportsOwnSkippedStatus(t *testing.T) {
	m := loadManifest(t, sharedStackCatalog)
	d := &fakeDriver{}
	results, err := runner(m, values.SourceFunc(emptySource), d).Run(
		context.Background(), m.Components, "aws", "apply", "123",
	)
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 2 {
		t.Fatalf("results = %+v, want one result per component", results)
	}
	if statusOf(results, "chats-secrets") != "applied" {
		t.Errorf("chats-secrets status = %s, want applied", statusOf(results, "chats-secrets"))
	}
	if statusOf(results, "chats") != "skipped" {
		t.Errorf("chats status = %s, want skipped", statusOf(results, "chats"))
	}
	if len(d.calls) != 2 || d.calls[0].stack != "chats" || d.calls[1].stack != "chats" {
		t.Errorf("driver calls = %v, want a plan and an apply on chats", calledStacks(d))
	}
}

func TestDevUsesComposeForComponents(t *testing.T) {
	m := loadManifest(t, catalog)
	compose := &fakeCompose{}
	r := &engine.Runner{
		Manifest:    m,
		Resolver:    &values.Resolver{Sources: []values.ValueSource{values.SourceFunc(emptySource)}},
		Driver:      &fakeDriver{},
		Compose:     compose,
		Credentials: carrier.Basic{},
		Ensurer:     &fakeEnsurer{},
		Store:       &fakeStore{},
		Approver:    &fakeApprover{},
		Guard:       &fakeGuard{},
	}
	results, err := r.Run(context.Background(), m.Components, "dev", "apply", "000000000000")
	if err != nil {
		t.Fatal(err)
	}
	if len(compose.calls) != 2 {
		t.Fatalf("compose calls = %+v, want 2", compose.calls)
	}
	if compose.calls[0].verb != "apply" || compose.calls[0].component != "queue" {
		t.Errorf("compose call = %+v", compose.calls[0])
	}
	if statusOf(results, "queue") != "applied" {
		t.Errorf("queue status = %s", statusOf(results, "queue"))
	}
}

func devRunner(m *manifest.Manifest, compose *fakeCompose) *engine.Runner {
	return &engine.Runner{
		Manifest:    m,
		Resolver:    &values.Resolver{Sources: []values.ValueSource{values.SourceFunc(emptySource)}},
		Driver:      &fakeDriver{},
		Compose:     compose,
		Credentials: carrier.Basic{},
		Ensurer:     &fakeEnsurer{},
		Store:       &fakeStore{},
		Approver:    &fakeApprover{},
		Guard:       &fakeGuard{},
	}
}

func devComponent(t *testing.T, m *manifest.Manifest) []manifest.Component {
	t.Helper()
	return selectComponents(t, m, "queue")
}

func TestDevApplySkipsRunningService(t *testing.T) {
	m := loadManifest(t, catalog)
	compose := &fakeCompose{snapshot: plan.Snapshot{
		Services: []plan.Service{{Name: "svc", Hash: "abc"}},
		Actual:   []plan.ServiceState{{Service: "svc", State: plan.StateRunning, Health: "healthy", Hash: "abc"}},
	}}
	results, err := devRunner(m, compose).Run(context.Background(), devComponent(t, m), "dev", "apply", "123")
	if err != nil {
		t.Fatal(err)
	}
	if len(compose.calls) != 0 {
		t.Fatalf("compose should not run: %+v", compose.calls)
	}
	if len(results) != 1 || results[0].Status != "skipped" {
		t.Fatalf("results = %+v", results)
	}
	if results[0].Detail != "svc running — no action" {
		t.Errorf("detail = %q", results[0].Detail)
	}
}

func TestDevApplyRecreatesDriftedService(t *testing.T) {
	m := loadManifest(t, catalog)
	compose := &fakeCompose{snapshot: plan.Snapshot{
		Services: []plan.Service{{Name: "svc", Hash: "new"}},
		Actual:   []plan.ServiceState{{Service: "svc", State: plan.StateRunning, Hash: "old"}},
	}}
	results, err := devRunner(m, compose).Run(context.Background(), devComponent(t, m), "dev", "apply", "123")
	if err != nil {
		t.Fatal(err)
	}
	if len(compose.calls) != 1 || !compose.calls[0].force || len(compose.calls[0].services) != 0 {
		t.Fatalf("compose calls = %+v", compose.calls)
	}
	if statusOf(results, "queue") != "applied" {
		t.Errorf("status = %s", statusOf(results, "queue"))
	}
}

func TestDevApplyStartsStoppedService(t *testing.T) {
	m := loadManifest(t, catalog)
	compose := &fakeCompose{snapshot: plan.Snapshot{
		Services: []plan.Service{{Name: "svc", Hash: "abc"}},
		Actual:   []plan.ServiceState{{Service: "svc", State: plan.StateExited, Hash: "abc"}},
	}}
	if _, err := devRunner(m, compose).Run(context.Background(), devComponent(t, m), "dev", "apply", "123"); err != nil {
		t.Fatal(err)
	}
	if len(compose.calls) != 1 || compose.calls[0].force {
		t.Fatalf("compose calls = %+v", compose.calls)
	}
	if len(compose.calls[0].services) != 1 || compose.calls[0].services[0] != "svc" {
		t.Errorf("services = %v", compose.calls[0].services)
	}
}

func TestDevPlanReportsStateWithoutRunningCompose(t *testing.T) {
	m := loadManifest(t, catalog)
	compose := &fakeCompose{snapshot: plan.Snapshot{
		Services: []plan.Service{{Name: "svc", Hash: "abc"}},
		Actual:   []plan.ServiceState{{Service: "svc", State: plan.StateRunning, Hash: "abc"}},
	}}
	results, err := devRunner(m, compose).Run(context.Background(), devComponent(t, m), "dev", "plan", "123")
	if err != nil {
		t.Fatal(err)
	}
	if len(compose.calls) != 0 {
		t.Fatalf("plan should not run compose: %+v", compose.calls)
	}
	if len(results) != 1 || results[0].Status != "planned" {
		t.Fatalf("results = %+v", results)
	}
	if results[0].Detail != "svc running — no action" {
		t.Errorf("detail = %q", results[0].Detail)
	}
}

func TestDevDestroySkipsWhenNoContainers(t *testing.T) {
	m := loadManifest(t, catalog)
	compose := &fakeCompose{snapshot: plan.Snapshot{
		Services: []plan.Service{{Name: "svc", Hash: "abc"}},
	}}
	results, err := devRunner(m, compose).Run(context.Background(), devComponent(t, m), "dev", "destroy", "123")
	if err != nil {
		t.Fatal(err)
	}
	if len(compose.calls) != 0 {
		t.Fatalf("compose should not run: %+v", compose.calls)
	}
	if len(results) != 1 || results[0].Status != "skipped" || results[0].Detail != "nothing running" {
		t.Fatalf("results = %+v", results)
	}
}

func TestDevApplyRunsIndependentComponentsInParallel(t *testing.T) {
	m := loadManifest(t, devCatalog)
	compose := &fakeCompose{delay: 100 * time.Millisecond}
	results, err := devRunner(m, compose).Run(context.Background(), m.Components, "dev", "apply", "123")
	if err != nil {
		t.Fatal(err)
	}
	if compose.maxInflight < 2 {
		t.Errorf("max in-flight compose calls = %d, want at least 2 overlapping", compose.maxInflight)
	}
	if compose.starts["app"] < compose.ends["mongo"] || compose.starts["app"] < compose.ends["cache"] {
		t.Errorf("app started at %d, want after mongo (%d) and cache (%d) finished", compose.starts["app"], compose.ends["mongo"], compose.ends["cache"])
	}
	if compose.starts["consumer"] < compose.ends["queue"] {
		t.Errorf("consumer started at %d, want after queue (%d) finished", compose.starts["consumer"], compose.ends["queue"])
	}
	for _, id := range []string{"cache", "mongo", "queue", "app", "consumer"} {
		if statusOf(results, id) != "applied" {
			t.Errorf("%s status = %q, want applied (results = %+v)", id, statusOf(results, id), results)
		}
	}
	if resultIndex(results, "app") < resultIndex(results, "mongo") || resultIndex(results, "consumer") < resultIndex(results, "queue") {
		t.Errorf("results should keep dependents after their dependencies: %+v", results)
	}
}

func TestDevPlanRunsIndependentComponentsInParallel(t *testing.T) {
	m := loadManifest(t, devCatalog)
	compose := &fakeCompose{delay: 100 * time.Millisecond}
	results, err := devRunner(m, compose).Run(context.Background(), m.Components, "dev", "plan", "123")
	if err != nil {
		t.Fatal(err)
	}
	if compose.maxInflight < 2 {
		t.Errorf("max in-flight compose calls = %d, want at least 2 overlapping", compose.maxInflight)
	}
	if len(results) != 5 {
		t.Fatalf("results = %+v, want 5 planned components", results)
	}
	for _, result := range results {
		if result.Status != "planned" {
			t.Errorf("%s status = %q, want planned", result.Component, result.Status)
		}
	}
}

func TestDevDestroyRunsLevelsInReverseInParallel(t *testing.T) {
	m := loadManifest(t, devCatalog)
	compose := &fakeCompose{
		delay: 100 * time.Millisecond,
		snapshot: plan.Snapshot{
			Services: []plan.Service{{Name: "svc", Hash: "abc"}},
			Actual:   []plan.ServiceState{{Service: "svc", State: plan.StateRunning, Hash: "abc"}},
		},
	}
	results, err := devRunner(m, compose).Run(context.Background(), m.Components, "dev", "destroy", "123")
	if err != nil {
		t.Fatal(err)
	}
	if compose.maxInflight < 2 {
		t.Errorf("max in-flight compose calls = %d, want at least 2 overlapping", compose.maxInflight)
	}
	if compose.ends["app"] > compose.starts["mongo"] || compose.ends["consumer"] > compose.starts["queue"] {
		t.Errorf("dependents should finish destroying before their dependencies start: starts = %v ends = %v", compose.starts, compose.ends)
	}
	for _, id := range []string{"cache", "mongo", "queue", "app", "consumer"} {
		if statusOf(results, id) != "destroyed" {
			t.Errorf("%s status = %q, want destroyed (results = %+v)", id, statusOf(results, id), results)
		}
	}
	if resultIndex(results, "app") > resultIndex(results, "mongo") || resultIndex(results, "consumer") > resultIndex(results, "queue") {
		t.Errorf("destroy results should list dependents before their dependencies: %+v", results)
	}
}

func TestDevFailureFinishesLevelThenStops(t *testing.T) {
	m := loadManifest(t, devCatalog)
	compose := &fakeCompose{failFor: "mongo"}
	results, err := devRunner(m, compose).Run(context.Background(), m.Components, "dev", "apply", "123")
	if err != nil {
		t.Fatal(err)
	}
	if statusOf(results, "mongo") != "failed" {
		t.Errorf("mongo status = %q, want failed (results = %+v)", statusOf(results, "mongo"), results)
	}
	for _, id := range []string{"cache", "queue"} {
		if statusOf(results, id) != "applied" {
			t.Errorf("%s status = %q, want applied: its level should finish despite the failure", id, statusOf(results, id))
		}
	}
	for _, id := range []string{"app", "consumer"} {
		if statusOf(results, id) != "skipped" {
			t.Errorf("%s should be reported skipped after a failed level (results = %+v)", id, results)
		}
		if _, ran := compose.starts[id]; ran {
			t.Errorf("%s compose started despite the failed level", id)
		}
	}
}

func outputEvents(progress *recordingProgress) []engine.Event {
	var got []engine.Event
	for _, event := range progress.events {
		if event.Type == "output" {
			got = append(got, event)
		}
	}
	return got
}

func TestDevApplyEmitsBuildingPhaseOnce(t *testing.T) {
	m := loadManifest(t, catalog)
	compose := &fakeCompose{lines: []string{
		"Image detectai-queue:latest Building",
		"#5 [2/4] RUN go build ./...",
		"Image detectai-queue:latest Building",
		"Image detectai-queue:latest Built",
	}}
	progress := &recordingProgress{}
	r := devRunner(m, compose)
	r.Progress = progress
	results, err := r.Run(context.Background(), devComponent(t, m), "dev", "apply", "123")
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 1 || results[0].Status != "applied" {
		t.Fatalf("results = %+v, want one applied component", results)
	}
	got := outputEvents(progress)
	if len(got) != 1 || got[0].Component != "queue" || got[0].Line != "building" {
		t.Errorf("output events = %+v, want one building event for queue", got)
	}
}

func TestDevBuildFailureIsLabelled(t *testing.T) {
	m := loadManifest(t, catalog)
	compose := &fakeCompose{
		failFor: "queue",
		stderr: "Image detectai-queue:latest Building\n" +
			"#10 [4/4] RUN go build ./...\n" +
			"failed to solve: process \"/bin/sh -c go build ./...\" did not complete successfully: exit code: 1\n",
	}
	results, err := devRunner(m, compose).Run(context.Background(), devComponent(t, m), "dev", "apply", "123")
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 1 || results[0].Status != "failed" {
		t.Fatalf("results = %+v, want one failed component", results)
	}
	if results[0].Detail != "build failed" {
		t.Errorf("detail = %q, want build failed", results[0].Detail)
	}
	if results[0].Err == nil || !strings.Contains(results[0].Err.Error(), "build failed") || !strings.Contains(results[0].Err.Error(), "did not complete") {
		t.Errorf("err = %v, want build failed wrapping the underlying error", results[0].Err)
	}
}

func TestDevPullFailureIsLabelled(t *testing.T) {
	m := loadManifest(t, catalog)
	compose := &fakeCompose{
		failFor: "queue",
		stderr: "Image postgres:16-alpine Pulling\n" +
			"error pulling image configuration: download failed: connection reset by peer\n",
	}
	results, err := devRunner(m, compose).Run(context.Background(), devComponent(t, m), "dev", "apply", "123")
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 1 || results[0].Status != "failed" {
		t.Fatalf("results = %+v, want one failed component", results)
	}
	if results[0].Detail != "pull failed" {
		t.Errorf("detail = %q, want pull failed", results[0].Detail)
	}
	if results[0].Err == nil || !strings.Contains(results[0].Err.Error(), "pull failed") || !strings.Contains(results[0].Err.Error(), "connection reset") {
		t.Errorf("err = %v, want pull failed wrapping the underlying error", results[0].Err)
	}
}

func TestDevFailureAfterSuccessfulBuildStaysGeneric(t *testing.T) {
	m := loadManifest(t, catalog)
	compose := &fakeCompose{
		failFor: "queue",
		stderr: "Image detectai-queue:latest Building\n" +
			"Image detectai-queue:latest Built\n" +
			"Container detectai-queue Error response from daemon: port is already allocated\n",
	}
	results, err := devRunner(m, compose).Run(context.Background(), devComponent(t, m), "dev", "apply", "123")
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 1 || results[0].Status != "failed" {
		t.Fatalf("results = %+v, want one failed component", results)
	}
	wantErr := "apply exited 1: Image detectai-queue:latest Built Container detectai-queue Error response from daemon: port is already allocated"
	if results[0].Err == nil || results[0].Err.Error() != wantErr {
		t.Errorf("err = %v, want %q", results[0].Err, wantErr)
	}
	if results[0].Detail == "build failed" {
		t.Errorf("detail = %q, want no build failed label after a successful build", results[0].Detail)
	}
}

func storeVerb(store *fakeStore, verb string) bool {
	for _, call := range store.calls {
		if call.verb == verb {
			return true
		}
	}
	return false
}

func TestPlanSkipsRestoreWhenLivePlaneEmpty(t *testing.T) {
	m := loadManifest(t, catalog)
	store := &fakeStore{restoreNotes: []string{"note: state ledger is empty after emulator restart; restoring /tmp/latest.tfstate"}}
	verifier := &fakeVerifier{liveEmpty: true}
	r := runner(m, values.SourceFunc(emptySource), &fakeDriver{})
	r.Store = store
	r.Verifier = verifier
	results, err := r.Run(context.Background(), selectComponents(t, m, "api-secrets"), "floci", "plan", "123")
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 1 || results[0].Status != "planned" {
		t.Fatalf("results = %+v, want one planned component", results)
	}
	if storeVerb(store, "restore") {
		t.Errorf("store calls = %+v, want no restore against an empty live plane", store.calls)
	}
	if joined := strings.Join(results[0].Notes, "\n"); strings.Contains(joined, "starting fresh after emulator restart") {
		t.Errorf("notes = %v, want no fresh-start note", results[0].Notes)
	}
}

func TestPlanRestoresWhenLivePlaneNotEmpty(t *testing.T) {
	m := loadManifest(t, catalog)
	store := &fakeStore{restoreNotes: []string{"note: state ledger is empty after emulator restart; restoring /tmp/latest.tfstate"}}
	verifier := &fakeVerifier{liveEmpty: false}
	r := runner(m, values.SourceFunc(emptySource), &fakeDriver{})
	r.Store = store
	r.Verifier = verifier
	results, err := r.Run(context.Background(), selectComponents(t, m, "api-secrets"), "floci", "plan", "123")
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 1 || results[0].Status != "planned" {
		t.Fatalf("results = %+v, want one planned component", results)
	}
	if !storeVerb(store, "restore") {
		t.Errorf("store calls = %+v, want a restore against a non-empty live plane", store.calls)
	}
}

func TestPlanFailureShowsStderrTail(t *testing.T) {
	m := loadManifest(t, catalog)
	d := &fakeDriver{
		failOn: "api",
		stderr: "Initializing the backend...\n" +
			"Error: reading Secrets Manager Secret (detectai/api/secrets): ResourceNotFoundException\n" +
			"provider error detail\n",
	}
	results, err := runner(m, values.SourceFunc(emptySource), d).Run(
		context.Background(), selectComponents(t, m, "api-secrets"), "floci", "plan", "123",
	)
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 1 || results[0].Status != "failed" {
		t.Fatalf("results = %+v, want one failed component", results)
	}
	wantErr := "plan exited 1: Error: reading Secrets Manager Secret (detectai/api/secrets): ResourceNotFoundException provider error detail"
	if results[0].Err == nil || results[0].Err.Error() != wantErr {
		t.Errorf("err = %v, want %q", results[0].Err, wantErr)
	}
}

func TestFlociSecretsRunInParallel(t *testing.T) {
	m := loadManifest(t, parallelCatalog)
	d := &fakeDriver{delay: 100 * time.Millisecond}
	results, err := runner(m, values.SourceFunc(emptySource), d).Run(context.Background(), m.Components, "floci", "plan", "000000000000")
	if err != nil {
		t.Fatal(err)
	}
	if d.maxInflight < 2 {
		t.Errorf("max in-flight driver calls = %d, want at least 2 overlapping", d.maxInflight)
	}
	calls := calledStacks(d)
	if len(calls) != 5 {
		t.Fatalf("driver calls = %v, want all five stacks", calls)
	}
	// Observability is independent: it shares the first level with infra,
	// and both run before the secrets level. First two calls are that pair
	// in parallel order.
	firstTwo := map[string]bool{calls[0]: true, calls[1]: true}
	if !firstTwo["infra"] || !firstTwo["observability"] {
		t.Fatalf("driver calls = %v, want infra and observability first, then the secrets stacks", calls)
	}
	for _, result := range results {
		if result.Status != "planned" {
			t.Errorf("%s status = %q, want planned (results = %+v)", result.Component, result.Status, results)
		}
	}
	if resultIndex(results, "queue") > resultIndex(results, "a-secrets") ||
		resultIndex(results, "obs") > resultIndex(results, "a-secrets") ||
		resultIndex(results, "a-secrets") > resultIndex(results, "b-secrets") ||
		resultIndex(results, "b-secrets") > resultIndex(results, "c-secrets") {
		t.Errorf("results should keep layer order (infra/observability before secrets): %+v", results)
	}
}

func TestFlociFailureFinishesSecretsLevel(t *testing.T) {
	m := loadManifest(t, parallelCatalog)
	d := &fakeDriver{failOn: "svc-b", delay: 20 * time.Millisecond}
	results, err := runner(m, values.SourceFunc(emptySource), d).Run(context.Background(), m.Components, "floci", "plan", "000000000000")
	if err != nil {
		t.Fatal(err)
	}
	if statusOf(results, "b-secrets") != "failed" {
		t.Errorf("b-secrets status = %q, want failed (results = %+v)", statusOf(results, "b-secrets"), results)
	}
	for _, id := range []string{"queue", "a-secrets", "c-secrets"} {
		if statusOf(results, id) != "planned" {
			t.Errorf("%s status = %q, want planned: its level should finish despite the failure", id, statusOf(results, id))
		}
	}
	if statusOf(results, "obs") != "planned" {
		t.Errorf("obs is independent and shares the first level, so it should still plan (results = %+v)", results)
	}
}

func TestFlociDestroyRunsLevelsInReverse(t *testing.T) {
	m := loadManifest(t, parallelCatalog)
	d := &fakeDriver{delay: 50 * time.Millisecond}
	r := runner(m, values.SourceFunc(emptySource), d)
	r.Store = &fakeStore{status: state.Status{LedgerPresent: true}}
	results, err := r.Run(context.Background(), m.Components, "floci", "destroy", "000000000000")
	if err != nil {
		t.Fatal(err)
	}
	calls := calledStacks(d)
	if len(calls) != 5 {
		t.Fatalf("driver calls = %v, want all five stacks", calls)
	}
	// Destroy reverses levels: secrets first, then the independent pair
	// (infra + observability) in the final level.
	lastTwo := map[string]bool{calls[3]: true, calls[4]: true}
	if !lastTwo["infra"] || !lastTwo["observability"] {
		t.Fatalf("driver calls = %v, want secrets first and infra+observability last", calls)
	}
	for _, result := range results {
		if result.Status != "destroyed" {
			t.Errorf("%s status = %q, want destroyed (results = %+v)", result.Component, result.Status, results)
		}
	}
}

func TestCredentialFailureSkipsRun(t *testing.T) {
	m := loadManifest(t, catalog)
	d := &fakeDriver{}
	want := errors.New("no credentials")
	r := &engine.Runner{
		Manifest:    m,
		Resolver:    &values.Resolver{Sources: []values.ValueSource{values.SourceFunc(emptySource)}},
		Driver:      d,
		Compose:     &fakeCompose{},
		Credentials: &fakeCredentials{err: want},
		Ensurer:     &fakeEnsurer{},
		Store:       &fakeStore{},
		Approver:    &fakeApprover{},
		Guard:       &fakeGuard{},
	}
	results, err := r.Run(context.Background(), m.Components, "aws", "plan", "123")
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 3 || results[0].Status != "failed" || results[0].Component != "queue" {
		t.Fatalf("results = %+v, want queue failed and dependents reported skipped", results)
	}
	if !errors.Is(results[0].Err, want) {
		t.Errorf("err = %v, want %v", results[0].Err, want)
	}
	if len(d.calls) != 0 {
		t.Errorf("driver should not run when credentials fail: %v", d.calls)
	}
}

func TestPartialInfraSelectionTargetsOnlySelectedModules(t *testing.T) {
	m := loadManifest(t, targetsCatalog)
	d := &fakeDriver{}
	results, err := runner(m, values.SourceFunc(emptySource), d).Run(
		context.Background(), selectComponents(t, m, "db"), "aws", "apply", "123",
	)
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 1 || results[0].Status != "applied" {
		t.Fatalf("results = %+v", results)
	}
	if len(d.calls) != 2 {
		t.Fatalf("driver calls = %d, want 2", len(d.calls))
	}
	want := []string{"module.aurora[0]"}
	if !reflect.DeepEqual(d.calls[1].targets, want) {
		t.Errorf("targets = %v, want %v", d.calls[0].targets, want)
	}
}

func TestFullInfraSelectionSuppressesTargets(t *testing.T) {
	m := loadManifest(t, targetsCatalog)
	d := &fakeDriver{}
	if _, err := runner(m, values.SourceFunc(emptySource), d).Run(
		context.Background(), selectComponents(t, m, "db", "cache"), "aws", "apply", "123",
	); err != nil {
		t.Fatal(err)
	}
	if len(d.calls) != 2 {
		t.Fatalf("driver calls = %d, want 2", len(d.calls))
	}
	if len(d.calls[0].targets) != 0 {
		t.Errorf("targets = %v, want none", d.calls[0].targets)
	}
}

func TestSecretsOnlySelectionHasNoTargets(t *testing.T) {
	m := loadManifest(t, catalog)
	d := &fakeDriver{}
	if _, err := runner(m, values.SourceFunc(emptySource), d).Run(
		context.Background(), selectComponents(t, m, "api-secrets"), "aws", "apply", "123",
	); err != nil {
		t.Fatal(err)
	}
	if len(d.calls) != 2 {
		t.Fatalf("driver calls = %d, want 2", len(d.calls))
	}
	if len(d.calls[0].targets) != 0 {
		t.Errorf("targets = %v, want none", d.calls[0].targets)
	}
}

func TestChannelProgressStampsRunGeneration(t *testing.T) {
	ch := make(chan engine.Event, 2)
	stamped := engine.ChannelProgress{Ch: ch, Ctx: engine.WithGen(context.Background(), 7)}
	stamped.Send(engine.Event{Type: "phase", Component: "cache", Line: "ledger checked"})
	if event := <-ch; event.Gen != 7 {
		t.Errorf("generation = %d, want 7 stamped at emission", event.Gen)
	}
	plain := engine.ChannelProgress{Ch: ch}
	plain.Send(engine.Event{Type: "phase", Component: "cache", Line: "ledger checked"})
	if event := <-ch; event.Gen != 0 {
		t.Errorf("generation = %d, want 0 without a generation context", event.Gen)
	}
}

func TestChannelProgressRefreshesContextAcrossRuns(t *testing.T) {
	m := loadManifest(t, catalog)
	ch := make(chan engine.Event, 128)
	r := runner(m, values.SourceFunc(emptySource), &fakeDriver{})
	r.Progress = engine.ChannelProgress{Ch: ch}

	drain := func() []engine.Event {
		var events []engine.Event
		for {
			select {
			case event := <-ch:
				events = append(events, event)
			default:
				return events
			}
		}
	}

	ctx1, cancel1 := context.WithCancel(engine.WithGen(context.Background(), 1))
	if _, err := r.Run(ctx1, selectComponents(t, m, "queue"), "floci", "plan", "000000000000"); err != nil {
		t.Fatal(err)
	}
	cancel1()
	first := drain()
	if len(first) == 0 {
		t.Fatal("first run emitted no events")
	}
	for _, event := range first {
		if event.Gen != 1 {
			t.Fatalf("first run event gen = %d, want 1 (%+v)", event.Gen, event)
		}
	}

	ctx2, cancel2 := context.WithCancel(engine.WithGen(context.Background(), 2))
	defer cancel2()
	if _, err := r.Run(ctx2, selectComponents(t, m, "queue"), "floci", "plan", "000000000000"); err != nil {
		t.Fatal(err)
	}
	second := drain()
	if len(second) != len(first) {
		t.Fatalf("second run emitted %d events, want %d like the first: %+v", len(second), len(first), second)
	}
	for _, event := range second {
		if event.Gen != 2 {
			t.Fatalf("second run event gen = %d, want 2 (stale context from run 1): %+v", event.Gen, event)
		}
	}
}

func TestProgressEventsForGroupedComponents(t *testing.T) {
	m := loadManifest(t, targetsCatalog)
	progress := &recordingProgress{}
	r := runner(m, values.SourceFunc(emptySource), &fakeDriver{})
	r.Progress = progress
	if _, err := r.Run(
		context.Background(), selectComponents(t, m, "cache", "db"), "aws", "apply", "123",
	); err != nil {
		t.Fatal(err)
	}
	var starts, dones []engine.Event
	for _, event := range progress.events {
		switch event.Type {
		case "start":
			starts = append(starts, event)
		case "done":
			dones = append(dones, event)
		}
	}
	if len(starts) != 1 {
		t.Fatalf("start events = %+v, want one combined start", starts)
	}
	if !reflect.DeepEqual(starts[0].Components, []string{"cache", "db"}) {
		t.Errorf("start components = %v, want [cache db]", starts[0].Components)
	}
	if len(dones) != 2 {
		t.Fatalf("done events = %+v, want two", dones)
	}
	if got := []string{dones[0].Result.Component, dones[1].Result.Component}; !reflect.DeepEqual(got, []string{"cache", "db"}) {
		t.Errorf("done components = %v", got)
	}
}

func TestProgressDoneEmittedPerUnitNotPerLevel(t *testing.T) {
	m := loadManifest(t, parallelCatalog)
	releaseInfra := make(chan struct{})
	released := false
	closeGate := func() {
		if !released {
			released = true
			close(releaseInfra)
		}
	}
	defer closeGate()

	obsDone := make(chan struct{}, 1)
	progress := &recordingProgress{onSend: func(event engine.Event) {
		if event.Type == "done" && event.Result.Component == "obs" {
			select {
			case obsDone <- struct{}{}:
			default:
			}
		}
	}}
	d := &fakeDriver{gates: map[string]chan struct{}{"infra": releaseInfra}}
	r := runner(m, values.SourceFunc(emptySource), d)
	r.Progress = progress
	components := selectComponents(t, m, "queue", "obs")

	type runOutcome struct {
		results []engine.Result
		err     error
	}
	outcome := make(chan runOutcome, 1)
	go func() {
		results, err := r.Run(context.Background(), components, "floci", "plan", "000000000000")
		outcome <- runOutcome{results: results, err: err}
	}()

	select {
	case <-obsDone:
	case <-time.After(10 * time.Second):
		t.Fatal("obs done event was not emitted while infra was still running")
	}
	for _, event := range progress.snapshot() {
		if event.Type == "done" && event.Result.Component == "queue" {
			t.Error("queue done event emitted before infra finished")
		}
	}

	closeGate()
	var got runOutcome
	select {
	case got = <-outcome:
	case <-time.After(10 * time.Second):
		t.Fatal("run did not finish after releasing infra")
	}
	if got.err != nil {
		t.Fatal(got.err)
	}
	if len(got.results) != 2 {
		t.Fatalf("results = %+v, want queue and obs", got.results)
	}
	for _, result := range got.results {
		if result.Status != "planned" {
			t.Errorf("%s status = %q, want planned", result.Component, result.Status)
		}
	}
	if resultIndex(got.results, "queue") > resultIndex(got.results, "obs") {
		t.Errorf("results should keep level order (queue before obs): %+v", got.results)
	}
	var doneOrder []string
	for _, event := range progress.snapshot() {
		if event.Type == "done" {
			doneOrder = append(doneOrder, event.Result.Component)
		}
	}
	if !reflect.DeepEqual(doneOrder, []string{"obs", "queue"}) {
		t.Errorf("done order = %v, want obs emitted before queue", doneOrder)
	}
}

func TestLevelStartIsSingleEventAndPhasesComeFromTerraformWork(t *testing.T) {
	m := loadManifest(t, flociComposeCatalog)
	d := &fakeDriver{}
	compose := &fakeCompose{snapshot: plan.Snapshot{
		Services: []plan.Service{{Name: "mongo", Hash: "abc"}},
		Actual:   []plan.ServiceState{{Service: "mongo", State: plan.StateExited, Hash: "abc"}},
	}}
	progress := &recordingProgress{}
	r := runner(m, values.SourceFunc(emptySource), d)
	r.Compose = compose
	r.Progress = progress
	results, err := r.Run(
		context.Background(), selectComponents(t, m, "queue", "mongo"), "floci", "apply", "000000000000",
	)
	if err != nil {
		t.Fatal(err)
	}
	if statusOf(results, "queue") != "applied" || statusOf(results, "mongo") != "applied" {
		t.Fatalf("results = %+v, want queue and mongo applied", results)
	}
	events := progress.snapshot()
	var starts []engine.Event
	for _, event := range events {
		if event.Type == "start" {
			starts = append(starts, event)
		}
	}
	if len(starts) != 1 {
		t.Fatalf("start events = %+v, want one combined level start", starts)
	}
	startSet := map[string]bool{}
	for _, id := range starts[0].Components {
		startSet[id] = true
	}
	if len(startSet) != 2 || !startSet["queue"] || !startSet["mongo"] {
		t.Errorf("level start components = %v, want queue and mongo", starts[0].Components)
	}
	var queuePhases []string
	queueDoneAt, snapshotAt := -1, -1
	for i, event := range events {
		if event.Type == "phase" && event.Component == "mongo" {
			t.Errorf("compose work emitted a phase event: %+v", event)
		}
		if event.Type == "phase" && event.Component == "queue" {
			queuePhases = append(queuePhases, event.Line)
			if event.Line == "snapshot saved" {
				snapshotAt = i
			}
		}
		if event.Type == "done" && event.Result.Component == "queue" {
			queueDoneAt = i
		}
	}
	if want := []string{"working…", "ledger checked", "snapshot saved"}; !reflect.DeepEqual(queuePhases, want) {
		t.Errorf("queue phases = %v, want %v", queuePhases, want)
	}
	if snapshotAt < 0 || queueDoneAt < 0 || snapshotAt > queueDoneAt {
		t.Errorf("snapshot phase should precede queue done (snapshot=%d done=%d)", snapshotAt, queueDoneAt)
	}
}

func TestNextLevelDoesNotStartBeforePreviousLevelFinishes(t *testing.T) {
	m := loadManifest(t, parallelCatalog)
	gate := make(chan struct{})
	released := false
	closeGate := func() {
		if !released {
			released = true
			close(gate)
		}
	}
	defer closeGate()

	obsDone := make(chan struct{}, 1)
	progress := &recordingProgress{onSend: func(event engine.Event) {
		if event.Type == "done" && event.Result.Component == "obs" {
			select {
			case obsDone <- struct{}{}:
			default:
			}
		}
	}}
	d := &fakeDriver{gates: map[string]chan struct{}{"infra": gate}}
	r := runner(m, values.SourceFunc(emptySource), d)
	r.Progress = progress

	type runOutcome struct {
		results []engine.Result
		err     error
	}
	outcome := make(chan runOutcome, 1)
	go func() {
		results, err := r.Run(context.Background(), m.Components, "floci", "plan", "000000000000")
		outcome <- runOutcome{results: results, err: err}
	}()

	select {
	case <-obsDone:
	case <-time.After(10 * time.Second):
		t.Fatal("obs done was not emitted while infra was gated")
	}
	for _, stack := range calledStacks(d) {
		if stack == "svc-a" || stack == "svc-b" || stack == "svc-c" {
			t.Errorf("secrets stack %q started before the infra level finished", stack)
		}
	}

	closeGate()
	var got runOutcome
	select {
	case got = <-outcome:
	case <-time.After(10 * time.Second):
		t.Fatal("run did not finish after releasing infra")
	}
	if got.err != nil {
		t.Fatal(got.err)
	}
	doneAt := map[string]int{}
	for i, event := range progress.snapshot() {
		if event.Type == "done" {
			doneAt[event.Result.Component] = i
		}
	}
	if doneAt["queue"] > doneAt["a-secrets"] {
		t.Errorf("secrets ticks must land after infra ticks (queue done=%d a-secrets done=%d)", doneAt["queue"], doneAt["a-secrets"])
	}
}

func TestFlociApplySubstitutesDockerForUnsupportedComponent(t *testing.T) {
	m := loadManifest(t, flociComposeCatalog)
	d := &fakeDriver{}
	compose := &fakeCompose{snapshot: plan.Snapshot{
		Services: []plan.Service{{Name: "mongo", Hash: "abc"}},
		Actual:   []plan.ServiceState{{Service: "mongo", State: plan.StateExited, Hash: "abc"}},
	}}
	r := runner(m, values.SourceFunc(emptySource), d)
	r.Compose = compose
	results, err := r.Run(
		context.Background(), selectComponents(t, m, "queue", "mongo"), "floci", "apply", "000000000000",
	)
	if err != nil {
		t.Fatal(err)
	}
	if statusOf(results, "mongo") != "applied" {
		t.Errorf("mongo status = %q, want applied via its Docker twin (results = %+v)", statusOf(results, "mongo"), results)
	}
	if statusOf(results, "queue") != "applied" {
		t.Errorf("queue status = %q, want applied via Terraform (results = %+v)", statusOf(results, "queue"), results)
	}
	if len(compose.calls) != 1 || compose.calls[0].verb != "apply" || compose.calls[0].component != "mongo" {
		t.Fatalf("compose calls = %+v, want one apply for mongo only", compose.calls)
	}
	// Guarded apply plans then applies for the queue work; both calls
	// carry only the queues target, never an Atlas one.
	if got := calledStacks(d); !reflect.DeepEqual(got, []string{"infra", "infra"}) {
		t.Fatalf("driver stacks = %v, want plan+apply for queue only", got)
	}
	for _, call := range d.calls {
		if want := []string{"module.queues[0]"}; !reflect.DeepEqual(call.targets, want) {
			t.Errorf("driver %s targets = %v, want %v (no atlas target on floci)", call.verb, call.targets, want)
		}
	}
}

func TestFlociPlanSubstitutesDockerWithoutRunning(t *testing.T) {
	m := loadManifest(t, flociComposeCatalog)
	d := &fakeDriver{}
	compose := &fakeCompose{snapshot: plan.Snapshot{
		Services: []plan.Service{{Name: "mongo", Hash: "abc"}},
		Actual:   []plan.ServiceState{{Service: "mongo", State: plan.StateRunning, Health: "healthy", Hash: "abc"}},
	}}
	r := runner(m, values.SourceFunc(emptySource), d)
	r.Compose = compose
	results, err := r.Run(
		context.Background(), selectComponents(t, m, "mongo"), "floci", "plan", "000000000000",
	)
	if err != nil {
		t.Fatal(err)
	}
	if len(compose.calls) != 0 {
		t.Fatalf("plan should not run compose: %+v", compose.calls)
	}
	if len(d.calls) != 0 {
		t.Fatalf("plan should not run the Terraform driver for mongo on floci: %+v", d.calls)
	}
	if len(results) != 1 || results[0].Status != "planned" {
		t.Fatalf("results = %+v, want one planned mongo", results)
	}
}

func TestFlociDestroySubstitutesDockerForUnsupportedComponent(t *testing.T) {
	m := loadManifest(t, flociComposeCatalog)
	d := &fakeDriver{}
	compose := &fakeCompose{snapshot: plan.Snapshot{
		Services: []plan.Service{{Name: "mongo", Hash: "abc"}},
		Actual:   []plan.ServiceState{{Service: "mongo", State: plan.StateRunning, Health: "healthy", Hash: "abc"}},
	}}
	r := runner(m, values.SourceFunc(emptySource), d)
	r.Compose = compose
	results, err := r.Run(
		context.Background(), selectComponents(t, m, "mongo"), "floci", "destroy", "000000000000",
	)
	if err != nil {
		t.Fatal(err)
	}
	if len(compose.calls) != 1 || compose.calls[0].verb != "destroy" || compose.calls[0].component != "mongo" {
		t.Fatalf("compose calls = %+v, want one destroy for mongo", compose.calls)
	}
	if len(d.calls) != 0 {
		t.Fatalf("destroy should not run the Terraform driver for mongo on floci: %+v", d.calls)
	}
	if statusOf(results, "mongo") != "destroyed" {
		t.Errorf("mongo status = %q, want destroyed (results = %+v)", statusOf(results, "mongo"), results)
	}
}

func TestDriverFailureStops(t *testing.T) {
	m := loadManifest(t, catalog)
	d := &fakeDriver{failOn: "infra"}
	results, err := runner(m, values.SourceFunc(emptySource), d).Run(
		context.Background(), m.Components, "aws", "apply", "123",
	)
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 3 || results[0].Status != "failed" || results[1].Status != "skipped" || results[2].Status != "skipped" {
		t.Errorf("results = %+v, want queue failed and dependents reported skipped", results)
	}
	if len(d.calls) != 1 {
		t.Errorf("driver calls = %d, want 1", len(d.calls))
	}
}

func TestEnsureRunsBeforeDriver(t *testing.T) {
	m := loadManifest(t, catalog)
	d := &fakeDriver{}
	ensurer := &fakeEnsurer{}
	r := runner(m, values.SourceFunc(emptySource), d)
	r.Ensurer = ensurer
	results, err := r.Run(
		context.Background(), selectComponents(t, m, "queue"), "floci", "apply", "000000000000",
	)
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 1 || results[0].Status != "applied" {
		t.Fatalf("results = %+v", results)
	}
	if len(ensurer.calls) != 1 || len(d.calls) != 2 {
		t.Fatalf("ensure calls = %d, driver calls = %d", len(ensurer.calls), len(d.calls))
	}
	call := ensurer.calls[0]
	if call.plane != "floci" || call.backend.Bucket != "detectai-infra-tfstate-000000000000" ||
		call.backend.Key != "infra/floci/terraform.tfstate" || call.backend.Endpoint != "http://localhost:4566" {
		t.Errorf("ensure call = %+v", call)
	}
	if call.env["AWS_ACCESS_KEY_ID"] != "test" || call.env["AWS_SECRET_ACCESS_KEY"] != "test" {
		t.Errorf("credentials overlay missing from ensure env: %+v", call.env)
	}
}

func TestEnsureFailureStops(t *testing.T) {
	m := loadManifest(t, catalog)
	d := &fakeDriver{}
	want := errors.New("emulator down")
	r := runner(m, values.SourceFunc(emptySource), d)
	r.Ensurer = &fakeEnsurer{err: want}
	results, err := r.Run(
		context.Background(), selectComponents(t, m, "queue"), "floci", "plan", "000000000000",
	)
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 1 || results[0].Status != "failed" {
		t.Fatalf("results = %+v", results)
	}
	if !errors.Is(results[0].Err, want) {
		t.Errorf("err = %v, want %v", results[0].Err, want)
	}
	if len(d.calls) != 0 {
		t.Errorf("driver should not run when ensure fails: %v", d.calls)
	}
}

func TestRestoreNotesAndSnapshotAfterApply(t *testing.T) {
	m := loadManifest(t, catalog)
	store := &fakeStore{
		restoreNotes: []string{"note: restoring latest.tfstate"},
		snapshotNotes: []string{
			"note: saved local state snapshot /home/orbit/state/infra/floci/latest.tfstate (serial 7)",
			"warning: could not prune old snapshot /home/orbit/state/infra/floci/old.tfstate: permission denied",
		},
	}
	r := runner(m, values.SourceFunc(emptySource), &fakeDriver{})
	r.Store = store
	results, err := r.Run(
		context.Background(), selectComponents(t, m, "queue"), "floci", "apply", "000000000000",
	)
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 1 || results[0].Status != "applied" {
		t.Fatalf("results = %+v", results)
	}
	if len(results[0].Notes) != 2 {
		t.Fatalf("notes = %v", results[0].Notes)
	}
	joined := strings.Join(results[0].Notes, "\n")
	if strings.Contains(joined, "saved local state snapshot") {
		t.Errorf("notes should not carry the saved-snapshot note after apply: %v", results[0].Notes)
	}
	if !strings.Contains(joined, "warning: could not prune old snapshot") {
		t.Errorf("notes should keep snapshot warnings after apply: %v", results[0].Notes)
	}
	if len(store.calls) != 2 || store.calls[0].verb != "restore" || store.calls[1].verb != "snapshot" {
		t.Fatalf("store calls = %+v", store.calls)
	}
	for _, call := range store.calls {
		if call.plane != "floci" || call.slug != "infra" {
			t.Errorf("store call = %+v", call)
		}
	}
}

func TestRestoreFailureStops(t *testing.T) {
	m := loadManifest(t, catalog)
	d := &fakeDriver{}
	want := errors.New("foreign snapshot")
	r := runner(m, values.SourceFunc(emptySource), d)
	r.Store = &fakeStore{restoreErr: want}
	results, err := r.Run(
		context.Background(), selectComponents(t, m, "queue"), "floci", "plan", "000000000000",
	)
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 1 || results[0].Status != "failed" || !errors.Is(results[0].Err, want) {
		t.Fatalf("results = %+v", results)
	}
	if len(d.calls) != 0 {
		t.Errorf("driver should not run when restore fails: %v", d.calls)
	}
}

func TestSnapshotFailureFailsApply(t *testing.T) {
	m := loadManifest(t, catalog)
	want := errors.New("disk full")
	r := runner(m, values.SourceFunc(emptySource), &fakeDriver{})
	r.Store = &fakeStore{snapshotErr: want}
	results, err := r.Run(
		context.Background(), selectComponents(t, m, "queue"), "floci", "apply", "000000000000",
	)
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 1 || results[0].Status != "failed" || !errors.Is(results[0].Err, want) {
		t.Fatalf("results = %+v", results)
	}
}

func TestApprovalRunsBeforeApply(t *testing.T) {
	m := loadManifest(t, catalog)
	approver := &fakeApprover{}
	d := &fakeDriver{}
	store := &fakeStore{}
	r := runner(m, values.SourceFunc(emptySource), d)
	r.Approver = approver
	r.Store = store
	results, err := r.Run(
		context.Background(), selectComponents(t, m, "queue"), "floci", "apply", "000000000000",
	)
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 1 || results[0].Status != "applied" {
		t.Fatalf("results = %+v", results)
	}
	if len(approver.calls) != 1 || approver.calls[0] != "apply floci/infra" {
		t.Errorf("approver calls = %v", approver.calls)
	}
	if len(d.calls) != 2 || d.calls[0].verb != "plan" || d.calls[1].verb != "apply" {
		t.Errorf("driver calls = %+v", d.calls)
	}
	if len(store.calls) != 2 || store.calls[1].verb != "snapshot" {
		t.Errorf("store calls = %+v", store.calls)
	}
}

func TestApprovalFailureStopsApply(t *testing.T) {
	m := loadManifest(t, catalog)
	want := errors.New("not confirmed")
	approver := &fakeApprover{err: want}
	d := &fakeDriver{}
	store := &fakeStore{}
	r := runner(m, values.SourceFunc(emptySource), d)
	r.Approver = approver
	r.Store = store
	results, err := r.Run(
		context.Background(), selectComponents(t, m, "queue"), "floci", "apply", "000000000000",
	)
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 1 || results[0].Status != "failed" || !errors.Is(results[0].Err, want) {
		t.Fatalf("results = %+v", results)
	}
	if len(d.calls) != 0 {
		t.Errorf("driver should not run without approval: %v", d.calls)
	}
	for _, call := range store.calls {
		if call.verb == "snapshot" {
			t.Error("snapshot should not run without a successful apply")
		}
	}
}

func TestGuardRunsPlanBeforeApply(t *testing.T) {
	m := loadManifest(t, catalog)
	d := &fakeDriver{}
	g := &fakeGuard{notes: []string{"note: guard cleared"}}
	r := runner(m, values.SourceFunc(emptySource), d)
	r.Guard = g
	results, err := r.Run(
		context.Background(), selectComponents(t, m, "queue"), "floci", "apply", "000000000000",
	)
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 1 || results[0].Status != "applied" {
		t.Fatalf("results = %+v", results)
	}
	if len(d.calls) != 2 || d.calls[0].verb != "plan" || d.calls[1].verb != "apply" {
		t.Fatalf("driver calls = %+v", d.calls)
	}
	if len(g.calls) != 1 || g.calls[0] != "infra|ok" {
		t.Errorf("guard calls = %v", g.calls)
	}
	if len(results[0].Notes) != 1 || results[0].Notes[0] != "note: guard cleared" {
		t.Errorf("notes = %v", results[0].Notes)
	}
}

func TestGuardFailureStopsApply(t *testing.T) {
	m := loadManifest(t, catalog)
	want := errors.New("board already live")
	d := &fakeDriver{}
	store := &fakeStore{}
	r := runner(m, values.SourceFunc(emptySource), d)
	r.Guard = &fakeGuard{err: want}
	r.Store = store
	results, err := r.Run(
		context.Background(), selectComponents(t, m, "queue"), "floci", "apply", "000000000000",
	)
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 1 || results[0].Status != "failed" || !errors.Is(results[0].Err, want) {
		t.Fatalf("results = %+v", results)
	}
	if len(d.calls) != 1 || d.calls[0].verb != "plan" {
		t.Errorf("only the guard plan should run: %+v", d.calls)
	}
	for _, call := range store.calls {
		if call.verb == "snapshot" {
			t.Error("snapshot should not run after a blocked apply")
		}
	}
}

func TestPlanFailureStopsApply(t *testing.T) {
	m := loadManifest(t, catalog)
	d := &fakeDriver{failOn: "infra"}
	g := &fakeGuard{}
	r := runner(m, values.SourceFunc(emptySource), d)
	r.Guard = g
	results, err := r.Run(
		context.Background(), selectComponents(t, m, "queue"), "floci", "apply", "000000000000",
	)
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 1 || results[0].Status != "failed" {
		t.Fatalf("results = %+v", results)
	}
	if len(d.calls) != 1 || d.calls[0].verb != "plan" {
		t.Errorf("apply should not run after a failed plan: %+v", d.calls)
	}
	if len(g.calls) != 0 {
		t.Errorf("guard should not run after a failed plan: %v", g.calls)
	}
}

func TestApprovalGate(t *testing.T) {
	approval := engine.NewApproval()
	plain := manifest.Stack{Name: "infra", Slug: "infra"}
	observability := manifest.Stack{Name: "observability", Slug: "observability"}

	if approval.NeedsConfirmation("floci", plain) {
		t.Error("floci plain stack should not need confirmation")
	}
	if !approval.NeedsConfirmation("aws", plain) {
		t.Error("aws plain stack should need confirmation")
	}
	if !approval.NeedsConfirmation("floci", observability) {
		t.Error("observability on floci publishes to real New Relic and should need confirmation")
	}

	if err := approval.Approve(context.Background(), "floci", plain); err != nil {
		t.Errorf("floci plain approve = %v", err)
	}
	err := approval.Approve(context.Background(), "aws", plain)
	if err == nil || !strings.Contains(err.Error(), "needs confirmation") {
		t.Errorf("aws approve = %v, want confirmation error", err)
	}
	if err := approval.Approve(context.Background(), "floci", observability); err == nil {
		t.Error("unconfirmed observability approve should fail")
	}

	approval.ConfirmFor("apply", "aws", []manifest.Stack{plain})
	if err := approval.Approve(context.Background(), "aws", plain); err != nil {
		t.Errorf("confirmed aws approve = %v", err)
	}
	// One-shot: the same confirmation must not authorize a second run.
	if err := approval.Approve(context.Background(), "aws", plain); err == nil {
		t.Error("replayed aws confirmation should fail")
	}
	// Scoped: confirming aws/plain does not approve floci/observability.
	approval.ConfirmFor("apply", "floci", []manifest.Stack{observability})
	if err := approval.Approve(context.Background(), "floci", observability); err != nil {
		t.Errorf("confirmed observability approve = %v", err)
	}
	// Destroy and recover always require their own confirmation.
	if err := approval.ApproveVerb(context.Background(), "destroy", "floci", plain); err == nil {
		t.Error("unconfirmed destroy on floci should fail")
	}
	if err := approval.ApproveVerb(context.Background(), "recover", "floci", observability); err == nil {
		t.Error("unconfirmed recover should fail")
	}
	approval.ConfirmFor("destroy", "floci", []manifest.Stack{plain})
	if err := approval.ApproveVerb(context.Background(), "destroy", "floci", plain); err != nil {
		t.Errorf("confirmed destroy approve = %v", err)
	}
	// A destroy confirmation never authorizes an apply.
	if err := approval.Approve(context.Background(), "aws", plain); err == nil {
		t.Error("destroy confirmation must not authorize apply")
	}
}

func TestStateStatusProbesAndReadsStore(t *testing.T) {
	m := loadManifest(t, catalog)
	stack, ok := m.StackNamed("infra")
	if !ok {
		t.Fatal("infra stack missing from catalog")
	}
	store := &fakeStore{status: state.Status{
		Bucket: "detectai-infra-tfstate-000000000000", Key: "infra/floci/terraform.tfstate", LedgerPresent: true,
		Snapshots: []state.SnapshotInfo{{Path: "/tmp/latest.tfstate", Serial: 7, SavedAt: "2026-12-06T12:00:00Z", Latest: true}},
	}}
	r := runner(m, values.SourceFunc(emptySource), &fakeDriver{})
	r.Store = store
	var probed []string
	r.Prober = func(_ context.Context, endpoint string) error {
		probed = append(probed, endpoint)
		return nil
	}

	views, err := r.StateStatus(context.Background(), "floci", "000000000000", []manifest.Stack{stack})
	if err != nil {
		t.Fatal(err)
	}
	if len(views) != 1 || views[0].Stack != "infra" || !views[0].LedgerPresent {
		t.Fatalf("views = %+v", views)
	}
	if len(views[0].Snapshots) != 1 || views[0].Snapshots[0].Serial != 7 || !views[0].Snapshots[0].Latest {
		t.Errorf("snapshots = %+v", views[0].Snapshots)
	}
	if len(probed) != 1 || probed[0] != "http://localhost:4566" {
		t.Errorf("probed = %v", probed)
	}
}

func TestStateStatusPopulatesSeeder(t *testing.T) {
	m := loadManifest(t, catalog)
	stack, ok := m.StackNamed("infra")
	if !ok {
		t.Fatal("infra stack missing from catalog")
	}
	stack.SeederRole = "detectai-infra-seeder"
	r := runner(m, values.SourceFunc(emptySource), &fakeDriver{})
	r.Store = &fakeStore{status: state.Status{Bucket: "detectai-infra-tfstate-000000000000", Key: "infra/floci/terraform.tfstate", Versions: 4}}
	r.Credentials = &fakeCredentials{seederCached: true}

	views, err := r.StateStatus(context.Background(), "aws", "123456789012", []manifest.Stack{stack})
	if err != nil {
		t.Fatal(err)
	}
	if len(views) != 1 || views[0].SeederRole != "detectai-infra-seeder" || !views[0].SessionCached {
		t.Errorf("views = %+v, want the seeder role with a cached session", views)
	}
	if views[0].Versions != 4 {
		t.Errorf("versions = %d, want 4 from the store status", views[0].Versions)
	}

	r.Credentials = carrier.Basic{}
	views, err = r.StateStatus(context.Background(), "aws", "123456789012", []manifest.Stack{stack})
	if err != nil {
		t.Fatal(err)
	}
	if len(views) != 1 || views[0].SeederRole != "" || views[0].SessionCached {
		t.Errorf("views = %+v, want no seeder status from basic credentials", views)
	}
}

func TestBackupAndRestoreState(t *testing.T) {
	m := loadManifest(t, catalog)
	store := &fakeStore{
		backupNotes: []string{"note: saved"},
		restoreFrom: []string{"note: restored"},
	}
	r := runner(m, values.SourceFunc(emptySource), &fakeDriver{})
	r.Store = store

	notes, err := r.BackupState(context.Background(), "floci", "000000000000", "infra")
	if err != nil {
		t.Fatal(err)
	}
	if len(notes) != 1 || notes[0] != "note: saved" {
		t.Fatalf("backup notes = %v", notes)
	}

	notes, err = r.RestoreState(context.Background(), "floci", "000000000000", "infra", "", true)
	if err != nil {
		t.Fatal(err)
	}
	if len(notes) != 1 || notes[0] != "note: restored" {
		t.Fatalf("restore notes = %v", notes)
	}
	if store.forceSeen == nil || !*store.forceSeen {
		t.Errorf("restore force = %v, want true", store.forceSeen)
	}
	var verbs []string
	for _, call := range store.calls {
		verbs = append(verbs, call.verb+"/"+call.slug)
	}
	if !reflect.DeepEqual(verbs, []string{"backup/infra", "restore-from/infra"}) {
		t.Errorf("store calls = %v", verbs)
	}

	if _, err := r.BackupState(context.Background(), "floci", "000000000000", "nope"); err == nil || !strings.Contains(err.Error(), "unknown stack") {
		t.Errorf("unknown stack err = %v", err)
	}
}

func TestStateStatusIgnoresBrokenValues(t *testing.T) {
	m := loadManifest(t, catalog)
	infra, _ := m.StackNamed("infra")
	api, _ := m.StackNamed("api")
	store := &fakeStore{status: state.Status{
		Bucket: "b", Key: "k", LedgerPresent: true,
		Snapshots: []state.SnapshotInfo{{Path: "/tmp/latest.tfstate", Serial: 7, Latest: true}},
	}}
	broken := values.SourceFunc(func(context.Context, manifest.Stack, values.LoadContext) (values.Values, error) {
		return nil, errors.New("env file broken")
	})
	r := runner(m, broken, &fakeDriver{})
	r.Store = store

	views, err := r.StateStatus(context.Background(), "floci", "000000000000", []manifest.Stack{infra, api})
	if err != nil {
		t.Fatal(err)
	}
	if len(views) != 2 {
		t.Fatalf("views = %+v, want both stacks listed despite broken values", views)
	}
	for _, view := range views {
		if view.Err != "" || !view.LedgerPresent {
			t.Errorf("view = %+v, want a healthy ledger view", view)
		}
	}

	r.Verifier = &fakeVerifier{}
	if _, _, err := r.VerifyReports(context.Background(), "floci", "000000000000", "api"); err == nil || !strings.Contains(err.Error(), "env file broken") {
		t.Errorf("verify err = %v, want the values error to still surface there", err)
	}
}

func TestStateStatusToleratesMissingSession(t *testing.T) {
	m := loadManifest(t, catalog)
	infra, _ := m.StackNamed("infra")
	api, _ := m.StackNamed("api")
	store := &fakeStore{status: state.Status{Bucket: "b", Key: "k", LedgerPresent: true}}
	r := runner(m, values.SourceFunc(emptySource), &fakeDriver{})
	r.Store = store
	r.Credentials = &fakeCredentials{forErr: map[string]error{"api": errors.New("no session for api")}}

	views, err := r.StateStatus(context.Background(), "floci", "000000000000", []manifest.Stack{infra, api})
	if err != nil {
		t.Fatal(err)
	}
	if len(views) != 2 || views[0].Err != "" || !views[0].LedgerPresent {
		t.Fatalf("healthy view = %+v", views)
	}
	if views[1].Err != "" || !views[1].LedgerPresent {
		t.Errorf("view without a session should still report status: %+v", views[1])
	}
}

func TestBackupRestoreIgnoreBrokenValues(t *testing.T) {
	m := loadManifest(t, catalog)
	store := &fakeStore{
		backupNotes: []string{"note: saved"},
		restoreFrom: []string{"note: restored"},
	}
	broken := values.SourceFunc(func(context.Context, manifest.Stack, values.LoadContext) (values.Values, error) {
		return nil, errors.New("env file broken")
	})
	r := runner(m, broken, &fakeDriver{})
	r.Store = store

	if notes, err := r.BackupState(context.Background(), "floci", "000000000000", "infra"); err != nil || len(notes) != 1 {
		t.Fatalf("backup = %v, %v", notes, err)
	}
	if notes, err := r.RestoreState(context.Background(), "floci", "000000000000", "infra", "", true); err != nil || len(notes) != 1 {
		t.Fatalf("restore = %v, %v", notes, err)
	}
}

const recoverCatalog = `version: 1
project: detectai
planes:
  aws: {}
  floci: {endpoint: http://localhost:4566}
  dev: {}
defaults:
  region: ap-southeast-2
layers:
  - name: observability
    stacks:
      - name: observability
        slug: observability
        driver: terraform
        terraform: TFROOT_PLACEHOLDER
    components:
      - {id: observability, label: Observability, stack: observability}
`

const generatedImports = "# Generated by orbit recovery on account 123456.\n\nimport {\n  to = module.dashboards.module.web.newrelic_one_dashboard_json.board\n  id = \"guid-web\"\n}\n"

func recoverRunner(t *testing.T, tfRoot string, d *fakeDriver) (*engine.Runner, *fakeGenerator, *fakeStore) {
	t.Helper()
	m := loadManifest(t, strings.ReplaceAll(recoverCatalog, "TFROOT_PLACEHOLDER", tfRoot))
	generator := &fakeGenerator{content: generatedImports, count: 1}
	store := &fakeStore{snapshotNotes: []string{"note: saved local state snapshot"}}
	r := runner(m, values.SourceFunc(emptySource), d)
	r.Recoverer = generator
	r.Store = store
	r.Guard = &fakeGuard{notes: []string{"note: plan guard cleared"}}
	return r, generator, store
}

func TestRecoverStateFlow(t *testing.T) {
	tfRoot := t.TempDir()
	importsPath := filepath.Join(tfRoot, "imports.tf")
	d := &fakeDriver{}
	var presentDuring []bool
	d.onCall = func(verb string) {
		_, err := os.Stat(importsPath)
		presentDuring = append(presentDuring, err == nil)
	}
	r, generator, store := recoverRunner(t, tfRoot, d)

	notes, err := r.RecoverState(context.Background(), "floci", "000000000000", "observability")
	if err != nil {
		t.Fatal(err)
	}
	if len(generator.calls) != 1 {
		t.Errorf("generator calls = %v", generator.calls)
	}
	if len(d.calls) != 2 || d.calls[0].verb != "plan" || d.calls[1].verb != "apply" {
		t.Fatalf("driver calls = %+v", d.calls)
	}
	if len(presentDuring) != 2 || !presentDuring[0] || !presentDuring[1] {
		t.Errorf("imports.tf should exist during plan and apply: %v", presentDuring)
	}
	if _, err := os.Stat(importsPath); !os.IsNotExist(err) {
		t.Errorf("imports.tf should be removed after recovery: %v", err)
	}
	joined := strings.Join(notes, "\n")
	for _, want := range []string{"note: generated", "with 1 imports", "guard cleared", "saved local state snapshot"} {
		if !strings.Contains(joined, want) {
			t.Errorf("notes missing %q: %v", want, notes)
		}
	}
	snapped := false
	for _, call := range store.calls {
		if call.verb == "snapshot" {
			snapped = true
		}
	}
	if !snapped {
		t.Errorf("snapshot should run after a successful recovery: %+v", store.calls)
	}
}

func TestRecoverStateGuardFailureRemovesImports(t *testing.T) {
	tfRoot := t.TempDir()
	d := &fakeDriver{}
	r, _, store := recoverRunner(t, tfRoot, d)
	want := errors.New("board already live")
	r.Guard = &fakeGuard{err: want}

	_, err := r.RecoverState(context.Background(), "floci", "000000000000", "observability")
	if !errors.Is(err, want) {
		t.Fatalf("err = %v, want %v", err, want)
	}
	if len(d.calls) != 1 || d.calls[0].verb != "plan" {
		t.Errorf("only the guard plan should run: %+v", d.calls)
	}
	if _, err := os.Stat(filepath.Join(tfRoot, "imports.tf")); !os.IsNotExist(err) {
		t.Errorf("imports.tf should be removed after a blocked recovery: %v", err)
	}
	for _, call := range store.calls {
		if call.verb == "snapshot" {
			t.Error("snapshot should not run after a blocked recovery")
		}
	}
}

func TestRecoverStateRefusesForeignImports(t *testing.T) {
	tfRoot := t.TempDir()
	importsPath := filepath.Join(tfRoot, "imports.tf")
	if err := os.WriteFile(importsPath, []byte("# hand written\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	d := &fakeDriver{}
	r, _, _ := recoverRunner(t, tfRoot, d)

	_, err := r.RecoverState(context.Background(), "floci", "000000000000", "observability")
	if err == nil || !strings.Contains(err.Error(), "refusing to overwrite") {
		t.Fatalf("err = %v", err)
	}
	content, readErr := os.ReadFile(importsPath)
	if readErr != nil || string(content) != "# hand written\n" {
		t.Errorf("foreign imports.tf should be untouched: %q, %v", content, readErr)
	}
	if len(d.calls) != 0 {
		t.Errorf("driver should not run: %+v", d.calls)
	}
}

func TestRecoverStateOverwritesStaleGeneratedImports(t *testing.T) {
	tfRoot := t.TempDir()
	importsPath := filepath.Join(tfRoot, "imports.tf")
	if err := os.WriteFile(importsPath, []byte(generatedImports), 0o600); err != nil {
		t.Fatal(err)
	}
	r, _, _ := recoverRunner(t, tfRoot, &fakeDriver{})

	if _, err := r.RecoverState(context.Background(), "floci", "000000000000", "observability"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(importsPath); !os.IsNotExist(err) {
		t.Errorf("stale generated imports.tf should be cleaned up: %v", err)
	}
}

func TestRecoverStateRejectsNonObservability(t *testing.T) {
	m := loadManifest(t, catalog)
	r := runner(m, values.SourceFunc(emptySource), &fakeDriver{})
	generator := &fakeGenerator{}
	r.Recoverer = generator

	_, err := r.RecoverState(context.Background(), "floci", "000000000000", "infra")
	if err == nil || !strings.Contains(err.Error(), "only supported for the observability stack") {
		t.Fatalf("err = %v", err)
	}
	if len(generator.calls) != 0 {
		t.Errorf("generator should not run for non-observability stacks: %v", generator.calls)
	}
}

func TestDestroyOptionsPurgeAndDrop(t *testing.T) {
	m := loadManifest(t, catalog)
	d := &fakeDriver{}
	store := &fakeStore{status: state.Status{LedgerPresent: true}, purgeOutcome: state.PurgeOutcome{Notes: []string{"purged state bucket detectai-infra-tfstate-000000000000 (3 object versions)"}, Versions: 3, LocalSnapshots: 2}}
	creds := &fakeCredentials{dropNotes: []string{"dropped seeder role detectai-infra-seeder"}}
	r := runner(m, values.SourceFunc(emptySource), d)
	r.Store = store
	r.Credentials = creds

	results, err := r.Run(context.Background(), selectComponents(t, m, "queue"), "floci", "destroy", "000000000000",
		engine.RunOptions{Destroy: engine.DestroyOptions{PurgeState: true, DropSeeder: true}})
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 1 || results[0].Status != "destroyed" {
		t.Fatalf("results = %+v", results)
	}
	joined := strings.Join(results[0].Notes, "\n")
	if !strings.Contains(joined, "purged state bucket") || !strings.Contains(joined, "dropped seeder role") {
		t.Errorf("notes = %v", results[0].Notes)
	}
	if results[0].PurgedVersions != 3 || results[0].LocalSnapshotsRemoved != 2 {
		t.Errorf("purge outcome = %d versions, %d local snapshots, want 3 and 2", results[0].PurgedVersions, results[0].LocalSnapshotsRemoved)
	}
	purged := false
	for _, call := range store.calls {
		if call.verb == "purge" {
			purged = true
		}
		if call.verb == "snapshot" {
			t.Errorf("destroy should not save a post-destroy snapshot: %+v", store.calls)
		}
	}
	if !purged {
		t.Errorf("store should purge after destroy: %+v", store.calls)
	}
	if len(creds.dropCalls) != 1 || creds.dropCalls[0] != "floci/infra" {
		t.Errorf("drop calls = %v", creds.dropCalls)
	}
}

func TestDestroyWithoutOptionsSkipsPurgeAndDrop(t *testing.T) {
	m := loadManifest(t, catalog)
	store := &fakeStore{status: state.Status{LedgerPresent: true}, localRemoved: 3}
	creds := &fakeCredentials{}
	r := runner(m, values.SourceFunc(emptySource), &fakeDriver{})
	r.Store = store
	r.Credentials = creds

	results, err := r.Run(context.Background(), selectComponents(t, m, "queue"), "floci", "destroy", "000000000000")
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 1 || results[0].Status != "destroyed" {
		t.Fatalf("results = %+v", results)
	}
	if results[0].LocalSnapshotsRemoved != 3 {
		t.Errorf("local snapshots removed = %d, want 3", results[0].LocalSnapshotsRemoved)
	}
	if !strings.Contains(strings.Join(results[0].Notes, "\n"), "removed 3 local snapshots") {
		t.Errorf("notes should report local snapshot removal: %v", results[0].Notes)
	}
	removedLocal := false
	for _, call := range store.calls {
		if call.verb == "purge" {
			t.Error("purge should not run without the destroy option")
		}
		if call.verb == "snapshot" {
			t.Error("destroy should not save a post-destroy snapshot")
		}
		if call.verb == "remove-local-snapshots" {
			removedLocal = true
		}
	}
	if !removedLocal {
		t.Errorf("destroy should always remove local snapshots: %+v", store.calls)
	}
	if len(creds.dropCalls) != 0 {
		t.Errorf("drop should not run without the destroy option: %v", creds.dropCalls)
	}
}

func TestDestroyWithoutLedgerReportsSkipped(t *testing.T) {
	m := loadManifest(t, catalog)
	store := &fakeStore{purgeOutcome: state.PurgeOutcome{Notes: []string{"purged state bucket detectai-infra-tfstate-000000000000 (0 object versions)"}}}
	creds := &fakeCredentials{dropNotes: []string{"seeder role detectai-infra-seeder already gone"}}
	d := &fakeDriver{}
	ensurer := &fakeEnsurer{}
	r := runner(m, values.SourceFunc(emptySource), d)
	r.Store = store
	r.Credentials = creds
	r.Ensurer = ensurer

	results, err := r.Run(context.Background(), selectComponents(t, m, "queue"), "floci", "destroy", "000000000000",
		engine.RunOptions{Destroy: engine.DestroyOptions{PurgeState: true, DropSeeder: true}})
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 1 || results[0].Status != "skipped" || results[0].Err != nil {
		t.Fatalf("results = %+v, want one skipped component with no error", results)
	}
	if len(calledStacks(d)) != 0 {
		t.Errorf("driver should not run when there is no ledger: %v", calledStacks(d))
	}
	if len(ensurer.calls) != 0 {
		t.Errorf("bucket should not be created when there is no ledger: %+v", ensurer.calls)
	}
	if !storeVerb(store, "purge") {
		t.Errorf("purge should still run when nothing was destroyed: %+v", store.calls)
	}
	if len(creds.dropCalls) != 1 {
		t.Errorf("drop should still run when nothing was destroyed: %v", creds.dropCalls)
	}
	if results[0].Cleanup.DropSeeder != "already gone" {
		t.Errorf("cleanup drop = %q, want already gone", results[0].Cleanup.DropSeeder)
	}
	if joined := strings.Join(results[0].Notes, "\n"); strings.Contains(joined, "starting fresh after emulator restart") {
		t.Errorf("notes = %v, want no fresh-start note", results[0].Notes)
	}
}

func TestDestroyWithUnverifiableLedgerSkipsTerraformAndReportsAlreadyGone(t *testing.T) {
	m := loadManifest(t, catalog)
	store := &fakeStore{
		statusErr:    errors.New("s3 wedged"),
		purgeOutcome: state.PurgeOutcome{AlreadyGone: true, Notes: []string{"note: state bucket detectai-infra-tfstate-000000000000 is already gone"}},
	}
	creds := &fakeCredentials{dropNotes: []string{"seeder role detectai-infra-seeder already gone"}}
	d := &fakeDriver{}
	ensurer := &fakeEnsurer{}
	r := runner(m, values.SourceFunc(emptySource), d)
	r.Store = store
	r.Credentials = creds
	r.Ensurer = ensurer

	results, err := r.Run(context.Background(), selectComponents(t, m, "queue"), "floci", "destroy", "000000000000",
		engine.RunOptions{Destroy: engine.DestroyOptions{PurgeState: true, DropSeeder: true}})
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 1 || results[0].Status != "skipped" || results[0].Err != nil {
		t.Fatalf("results = %+v, want one skipped component with no error", results)
	}
	if len(calledStacks(d)) != 0 {
		t.Errorf("terraform destroy should not run against an unverifiable ledger: %v", calledStacks(d))
	}
	if len(ensurer.calls) != 0 {
		t.Errorf("bucket should not be created when the ledger is unverifiable: %+v", ensurer.calls)
	}
	if !storeVerb(store, "purge") {
		t.Errorf("purge should still run when the ledger is unverifiable: %+v", store.calls)
	}
	if len(creds.dropCalls) != 1 {
		t.Errorf("drop should still run when the ledger is unverifiable: %v", creds.dropCalls)
	}
	if results[0].Cleanup.Purge != "ok" || !results[0].StateAlreadyGone {
		t.Errorf("cleanup = %+v alreadyGone=%v, want purge ok with already gone", results[0].Cleanup, results[0].StateAlreadyGone)
	}
}

func TestDestroyWithUnverifiableLedgerFailsWhenPurgeDeletesBucket(t *testing.T) {
	m := loadManifest(t, catalog)
	store := &fakeStore{
		statusErr:    errors.New("s3 wedged"),
		purgeOutcome: state.PurgeOutcome{Notes: []string{"purged state bucket detectai-infra-tfstate-000000000000 (0 object versions)"}},
	}
	creds := &fakeCredentials{dropNotes: []string{"seeder role detectai-infra-seeder already gone"}}
	d := &fakeDriver{}
	r := runner(m, values.SourceFunc(emptySource), d)
	r.Store = store
	r.Credentials = creds

	results, err := r.Run(context.Background(), selectComponents(t, m, "queue"), "floci", "destroy", "000000000000",
		engine.RunOptions{Destroy: engine.DestroyOptions{PurgeState: true, DropSeeder: true}})
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 1 || results[0].Status != "failed" {
		t.Fatalf("results = %+v, want one failed component", results)
	}
	if results[0].Err == nil || !strings.Contains(results[0].Err.Error(), "could not be verified") {
		t.Errorf("err = %v, want unverifiable ledger error", results[0].Err)
	}
	if len(calledStacks(d)) != 0 {
		t.Errorf("terraform destroy should not run against an unverifiable ledger: %v", calledStacks(d))
	}
	if results[0].Cleanup.Purge != "ok" {
		t.Errorf("cleanup purge = %q, want ok (purge ran even though terraform did not)", results[0].Cleanup.Purge)
	}
}

func TestFlociDestroyStampsCleanupOntoComposeSibling(t *testing.T) {
	m := loadManifest(t, flociComposeCatalog)
	d := &fakeDriver{}
	compose := &fakeCompose{snapshot: plan.Snapshot{
		Services: []plan.Service{{Name: "mongo", Hash: "abc"}},
	}}
	store := &fakeStore{purgeOutcome: state.PurgeOutcome{Notes: []string{"purged state bucket detectai-infra-tfstate-000000000000 (0 object versions)"}}}
	creds := &fakeCredentials{dropNotes: []string{"dropped seeder role detectai-infra-seeder"}}
	r := runner(m, values.SourceFunc(emptySource), d)
	r.Compose = compose
	r.Store = store
	r.Credentials = creds

	results, err := r.Run(
		context.Background(), selectComponents(t, m, "queue", "cache", "mongo"), "floci", "destroy", "000000000000",
		engine.RunOptions{Destroy: engine.DestroyOptions{PurgeState: true, DropSeeder: true}},
	)
	if err != nil {
		t.Fatal(err)
	}
	if statusOf(results, "mongo") != "skipped" {
		t.Fatalf("mongo status = %q, want skipped (results = %+v)", statusOf(results, "mongo"), results)
	}
	result := results[resultIndex(results, "mongo")]
	if result.Cleanup.Purge != "ok" || result.Cleanup.DropSeeder != "ok" {
		t.Errorf("cleanup = %+v, want the Terraform sibling's outcome stamped onto mongo", result.Cleanup)
	}
	purges := 0
	for _, call := range store.calls {
		if call.verb == "purge" {
			purges++
		}
	}
	if purges != 1 {
		t.Errorf("purge calls = %d, want exactly 1: %+v", purges, store.calls)
	}
	if len(creds.dropCalls) != 1 {
		t.Errorf("drop calls = %v, want exactly 1", creds.dropCalls)
	}
}

const composeOnlyCatalog = `version: 1
project: detectai
planes:
  floci: {endpoint: http://localhost:4566}
  aws: {}
  dev: {}
defaults:
  region: ap-southeast-2
schema:
  resources:
    atlas_cluster:
      planes: [aws]
      tf_var: atlas_clusters
      tf_var_shape: values
      attributes:
        keys: {type: list, required: true}
layers:
  - name: infra
    stacks:
      - name: mongoonly
        slug: mongoonly
        driver: terraform
    components:
      - id: mongo
        label: Mongo
        stack: mongoonly
        resources:
          - type: atlas_cluster
            name: m
            attributes:
              keys: [api_key]
        compose: infra/docker/mongo/compose.yml
`

func TestComposeOnlyDestroyRunsCleanupOnce(t *testing.T) {
	m := loadManifest(t, composeOnlyCatalog)
	d := &fakeDriver{}
	compose := &fakeCompose{snapshot: plan.Snapshot{
		Services: []plan.Service{{Name: "mongo", Hash: "abc"}},
	}}
	store := &fakeStore{purgeOutcome: state.PurgeOutcome{Notes: []string{"purged state bucket detectai-mongoonly-tfstate-000000000000 (0 object versions)"}}}
	creds := &fakeCredentials{dropNotes: []string{"dropped seeder role detectai-mongoonly-seeder"}}
	r := runner(m, values.SourceFunc(emptySource), d)
	r.Compose = compose
	r.Store = store
	r.Credentials = creds

	results, err := r.Run(
		context.Background(), selectComponents(t, m, "mongo"), "floci", "destroy", "000000000000",
		engine.RunOptions{Destroy: engine.DestroyOptions{PurgeState: true, DropSeeder: true}},
	)
	if err != nil {
		t.Fatal(err)
	}
	if statusOf(results, "mongo") != "skipped" {
		t.Fatalf("mongo status = %q, want skipped (results = %+v)", statusOf(results, "mongo"), results)
	}
	result := results[resultIndex(results, "mongo")]
	if result.Cleanup.Purge != "ok" || result.Cleanup.DropSeeder != "ok" {
		t.Errorf("cleanup = %+v, want purge and drop recorded for the compose-only stack", result.Cleanup)
	}
	purges := 0
	for _, call := range store.calls {
		if call.verb == "purge" {
			purges++
		}
	}
	if purges != 1 {
		t.Errorf("purge calls = %d, want exactly 1: %+v", purges, store.calls)
	}
	if len(creds.dropCalls) != 1 {
		t.Errorf("drop calls = %v, want exactly 1", creds.dropCalls)
	}
}

func TestAuditFailureFailsApply(t *testing.T) {
	tfRoot := t.TempDir()
	m := loadManifest(t, strings.ReplaceAll(recoverCatalog, "TFROOT_PLACEHOLDER", tfRoot))
	want := errors.New("board audit failed: duplicated board")
	auditor := &fakeAuditor{notes: []string{"warning: board not managed by this stack: X"}, err: want}
	d := &fakeDriver{}
	store := &fakeStore{}
	r := runner(m, values.SourceFunc(emptySource), d)
	r.Auditor = auditor
	r.Store = store

	results, err := r.Run(context.Background(), selectComponents(t, m, "observability"), "floci", "apply", "000000000000")
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 1 || results[0].Status != "failed" || !errors.Is(results[0].Err, want) {
		t.Fatalf("results = %+v", results)
	}
	if len(auditor.calls) != 1 || auditor.calls[0] != "observability" {
		t.Errorf("auditor calls = %v", auditor.calls)
	}
	if len(d.calls) != 2 || d.calls[1].verb != "apply" {
		t.Errorf("driver should still apply before the audit: %+v", d.calls)
	}
	snapped := false
	for _, call := range store.calls {
		if call.verb == "snapshot" {
			snapped = true
		}
	}
	if !snapped {
		t.Errorf("snapshot should run before the audit: %+v", store.calls)
	}
	if !strings.Contains(strings.Join(results[0].Notes, "\n"), "warning: board not managed") {
		t.Errorf("audit warning notes should be kept: %v", results[0].Notes)
	}
}

const secretsCatalog = `version: 1
project: detectai
planes:
  aws: {}
  floci: {endpoint: http://localhost:4566}
  dev: {}
defaults:
  region: ap-southeast-2
schema:
  resources:
    secrets_blob:
      tf_var: blob
      tf_var_shape: values
      attributes:
        keys: {type: list, required: true}
    ssm_parameters:
      tf_var: ssm_parameters
      tf_var_shape: values
      attributes:
        keys: {type: list, required: true}
layers:
  - name: secrets
    planes: [floci, aws]
    stacks:
      - name: chats
        slug: chats
        driver: terraform
        terraform: secrets/terraform
    components:
      - id: chats-secrets
        label: Chats secrets
        stack: chats
        resources:
          - type: secrets_blob
            name: detectai/chats/secrets
            attributes:
              keys: [API_KEY]
          - type: ssm_parameters
            name: /detectai/chats/
            attributes:
              keys: [PORT]
`

func TestVerifyRunsAfterApply(t *testing.T) {
	m := loadManifest(t, secretsCatalog)
	verifier := &fakeVerifier{
		reportRows: []secretsverify.Row{
			{Kind: "secret", Key: "API_KEY", Name: "API_KEY", Status: "matched", LiveLen: 10, LiveFP: "abc123abc123"},
			{Kind: "ssm", Key: "PORT", Name: "/detectai/chats/PORT", Prefix: "/detectai/chats/", Status: "matched", LiveLen: 4, LiveFP: "def456def456"},
		},
		loadedKey: "API_KEY",
	}
	store := &fakeStore{}
	r := runner(m, values.SourceFunc(func(_ context.Context, _ manifest.Stack, _ values.LoadContext) (values.Values, error) {
		return values.Values{"API_KEY": "secret-key", "PORT": "4000"}, nil
	}), &fakeDriver{})
	r.Verifier = verifier
	r.Store = store

	results, err := r.Run(context.Background(), selectComponents(t, m, "chats-secrets"), "floci", "apply", "000000000000")
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 1 || results[0].Status != "applied" {
		t.Fatalf("results = %+v", results)
	}
	if len(verifier.calls) != 1 || verifier.calls[0] != "chats" {
		t.Errorf("verifier calls = %v", verifier.calls)
	}
	if verifier.loadedVal != "secret-key" {
		t.Errorf("verifier should receive the resolved values, got %q for API_KEY", verifier.loadedVal)
	}
	snapped := false
	for _, call := range store.calls {
		if call.verb == "snapshot" {
			snapped = true
		}
	}
	if !snapped {
		t.Errorf("snapshot should run before verification: %+v", store.calls)
	}
	if len(results[0].Verification) != 2 {
		t.Errorf("verification rows = %+v, want the report rows", results[0].Verification)
	}
	if results[0].Detail != "verified — 2 keys matched" {
		t.Errorf("detail = %q, want verified summary", results[0].Detail)
	}
	if strings.Contains(strings.Join(results[0].Notes, "\n"), "verify: seeded plane matches") {
		t.Errorf("notes = %v, want no verify note lines (rows render as a table)", results[0].Notes)
	}
}

func TestVerifyFailureFailsApply(t *testing.T) {
	m := loadManifest(t, secretsCatalog)
	want := errors.New("verify failed: PORT does not match values")
	r := runner(m, values.SourceFunc(emptySource), &fakeDriver{})
	r.Verifier = &fakeVerifier{reportErr: want}

	results, err := r.Run(context.Background(), selectComponents(t, m, "chats-secrets"), "floci", "apply", "000000000000")
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 1 || results[0].Status != "failed" || !errors.Is(results[0].Err, want) {
		t.Fatalf("results = %+v", results)
	}
}

func TestVerifySkippedForNonSecretsStack(t *testing.T) {
	m := loadManifest(t, catalog)
	verifier := &fakeVerifier{}
	r := runner(m, values.SourceFunc(emptySource), &fakeDriver{})
	r.Verifier = verifier

	results, err := r.Run(context.Background(), selectComponents(t, m, "queue"), "floci", "apply", "000000000000")
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 1 || results[0].Status != "applied" {
		t.Fatalf("results = %+v", results)
	}
	if len(verifier.calls) != 0 {
		t.Errorf("verifier should not run for stacks without secrets resources: %v", verifier.calls)
	}
}

func TestDestroyForceDeleteRunsBeforePurge(t *testing.T) {
	m := loadManifest(t, secretsCatalog)
	store := &fakeStore{status: state.Status{LedgerPresent: true}, purgeOutcome: state.PurgeOutcome{Notes: []string{"purged state bucket"}}}
	creds := &fakeCredentials{dropNotes: []string{"dropped seeder role"}}
	forcer := &fakeForcer{notes: []string{"force-deleted secret detectai/chats/secrets (no recovery window)"}}
	r := runner(m, values.SourceFunc(emptySource), &fakeDriver{})
	r.Store = store
	r.Credentials = creds
	r.Forcer = forcer

	results, err := r.Run(context.Background(), selectComponents(t, m, "chats-secrets"), "aws", "destroy", "123456789012",
		engine.RunOptions{Destroy: engine.DestroyOptions{PurgeState: true, DropSeeder: true, ForceDelete: true}})
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 1 || results[0].Status != "destroyed" {
		t.Fatalf("results = %+v", results)
	}
	if len(forcer.calls) != 1 || forcer.calls[0] != "detectai/chats/secrets" {
		t.Errorf("forcer calls = %v", forcer.calls)
	}
	joined := strings.Join(results[0].Notes, "\n")
	forceAt := strings.Index(joined, "force-deleted secret")
	purgeAt := strings.Index(joined, "purged state bucket")
	dropAt := strings.Index(joined, "dropped seeder role")
	if forceAt < 0 || purgeAt < 0 || dropAt < 0 || !(forceAt < purgeAt && purgeAt < dropAt) {
		t.Errorf("notes should order force-delete, purge, drop: %v", results[0].Notes)
	}
}

func TestDestroyForceDeleteSkippedOnFloci(t *testing.T) {
	m := loadManifest(t, secretsCatalog)
	forcer := &fakeForcer{}
	r := runner(m, values.SourceFunc(emptySource), &fakeDriver{})
	r.Store = &fakeStore{status: state.Status{LedgerPresent: true}}
	r.Forcer = forcer

	results, err := r.Run(context.Background(), selectComponents(t, m, "chats-secrets"), "floci", "destroy", "000000000000",
		engine.RunOptions{Destroy: engine.DestroyOptions{ForceDelete: true}})
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 1 || results[0].Status != "destroyed" {
		t.Fatalf("results = %+v", results)
	}
	if len(forcer.calls) != 0 {
		t.Errorf("forcer should not run on the emulator plane: %v", forcer.calls)
	}
	if !strings.Contains(strings.Join(results[0].Notes, "\n"), "no effect on the emulator") {
		t.Errorf("notes = %v", results[0].Notes)
	}
}

func TestDropSeederState(t *testing.T) {
	m := loadManifest(t, catalog)
	creds := &fakeCredentials{dropNotes: []string{"dropped seeder role detectai-infra-seeder"}}
	r := runner(m, values.SourceFunc(emptySource), &fakeDriver{})
	r.Credentials = creds

	notes, err := r.DropSeederState(context.Background(), "aws", "123456789012", "infra")
	if err != nil {
		t.Fatal(err)
	}
	if len(notes) != 1 || !strings.Contains(notes[0], "dropped seeder role") {
		t.Fatalf("notes = %v", notes)
	}
	if len(creds.dropCalls) != 1 || creds.dropCalls[0] != "aws/infra" {
		t.Errorf("drop calls = %v", creds.dropCalls)
	}
	if _, err := r.DropSeederState(context.Background(), "aws", "123456789012", "nope"); err == nil || !strings.Contains(err.Error(), "unknown stack") {
		t.Errorf("unknown stack err = %v", err)
	}
}

func TestAuditCleanKeepsApplied(t *testing.T) {
	tfRoot := t.TempDir()
	m := loadManifest(t, strings.ReplaceAll(recoverCatalog, "TFROOT_PLACEHOLDER", tfRoot))
	r := runner(m, values.SourceFunc(emptySource), &fakeDriver{})
	r.Auditor = &fakeAuditor{notes: []string{"audit: clean — 3 boards"}}

	results, err := r.Run(context.Background(), selectComponents(t, m, "observability"), "floci", "apply", "000000000000")
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 1 || results[0].Status != "applied" {
		t.Fatalf("results = %+v", results)
	}
	if !strings.Contains(strings.Join(results[0].Notes, "\n"), "audit: clean") {
		t.Errorf("notes = %v", results[0].Notes)
	}
}
