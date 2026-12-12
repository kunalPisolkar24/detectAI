package engine_test

import (
	"context"
	"strings"
	"testing"

	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/engine"
	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/manifest"
	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/plan"
	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/state"
	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/values"
)

const twoModuleCatalog = `version: 1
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
      - id: cache
        label: Cache
        stack: infra
        resources:
          - {type: elasticache_serverless, name: c}
`

func TestTargetedDestroyWithPurgeStateRefusedBeforeMutation(t *testing.T) {
	m := loadManifest(t, twoModuleCatalog)
	d := &fakeDriver{}
	store := &fakeStore{status: state.Status{LedgerPresent: true}}
	r := runner(m, values.SourceFunc(emptySource), d)
	r.Store = store
	approval := engine.NewApproval()
	r.Approver = approval
	stack, ok := m.StackNamed("infra")
	if !ok {
		t.Fatal("infra stack missing")
	}
	approval.ConfirmFor("destroy", "floci", []manifest.Stack{stack})

	_, err := r.Run(
		context.Background(), selectComponents(t, m, "queue"), "floci", "destroy", "000000000000",
		engine.RunOptions{Destroy: engine.DestroyOptions{PurgeState: true}},
	)
	if err == nil || !strings.Contains(err.Error(), "--purge-state") {
		t.Fatalf("err = %v, want targeted purge refusal", err)
	}
	if len(d.calls) != 0 {
		t.Errorf("driver should not run: %+v", d.calls)
	}
	if len(store.calls) != 0 {
		t.Errorf("store should not be touched: %+v", store.calls)
	}

	// Whole-stack destroy with purge is still allowed.
	approval.ConfirmFor("destroy", "floci", []manifest.Stack{stack})
	results, err := r.Run(
		context.Background(), selectComponents(t, m, "queue", "cache"), "floci", "destroy", "000000000000",
		engine.RunOptions{Destroy: engine.DestroyOptions{PurgeState: true}},
	)
	if err != nil {
		t.Fatalf("whole-stack destroy err = %v", err)
	}
	if len(results) == 0 || results[0].Status != "destroyed" {
		t.Errorf("whole-stack results = %+v, want destroyed", results)
	}
}

func purgeRunner(m *manifest.Manifest, d *fakeDriver, compose *fakeCompose, planes ...string) *engine.Runner {
	r := runner(m, values.SourceFunc(emptySource), d)
	r.Compose = compose
	r.Store = &fakeStore{status: state.Status{LedgerPresent: true}}
	approval := engine.NewApproval()
	r.Approver = approval
	stack, ok := m.StackNamed("infra")
	if !ok {
		panic("infra stack missing")
	}
	for _, plane := range planes {
		approval.ConfirmFor("destroy", plane, []manifest.Stack{stack})
	}
	return r
}

func runningMongoCompose() *fakeCompose {
	return &fakeCompose{snapshot: plan.Snapshot{
		Services: []plan.Service{{Name: "mongo", Hash: "abc"}},
		Actual:   []plan.ServiceState{{Service: "mongo", State: plan.StateRunning, Health: "healthy", Hash: "abc"}},
	}}
}

func TestFlociWholeInfraPurgeDestroyAllowedWithComposeMongo(t *testing.T) {
	m := loadManifest(t, flociComposeCatalog)
	d := &fakeDriver{}
	compose := runningMongoCompose()
	r := purgeRunner(m, d, compose, "floci")
	results, err := r.Run(
		context.Background(), selectComponents(t, m, "queue", "cache", "mongo"), "floci", "destroy", "000000000000",
		engine.RunOptions{Destroy: engine.DestroyOptions{PurgeState: true}},
	)
	if err != nil {
		t.Fatalf("whole-infra purge destroy err = %v, want allowed", err)
	}
	if statusOf(results, "queue") != "destroyed" || statusOf(results, "cache") != "destroyed" || statusOf(results, "mongo") != "destroyed" {
		t.Errorf("results = %+v, want queue, cache and mongo destroyed", results)
	}
	if len(compose.calls) != 1 || compose.calls[0].verb != "destroy" || compose.calls[0].component != "mongo" {
		t.Errorf("compose calls = %+v, want one destroy for mongo", compose.calls)
	}
	if got := calledStacks(d); len(got) != 1 || got[0] != "infra" {
		t.Errorf("driver stacks = %v, want one infra destroy", got)
	}
}

func TestFlociPartialPurgeDestroyRefused(t *testing.T) {
	for _, id := range []string{"queue", "mongo"} {
		m := loadManifest(t, flociComposeCatalog)
		d := &fakeDriver{}
		compose := runningMongoCompose()
		r := purgeRunner(m, d, compose, "floci")
		_, err := r.Run(
			context.Background(), selectComponents(t, m, id), "floci", "destroy", "000000000000",
			engine.RunOptions{Destroy: engine.DestroyOptions{PurgeState: true}},
		)
		if err == nil || !strings.Contains(err.Error(), "--purge-state needs the whole \"infra\" stack") {
			t.Fatalf("%s-only purge destroy err = %v, want whole-stack refusal", id, err)
		}
		if len(d.calls) != 0 || len(compose.calls) != 0 {
			t.Errorf("%s-only purge destroy should not mutate: driver=%+v compose=%+v", id, d.calls, compose.calls)
		}
	}
}

func TestAwsWholeInfraPurgeDestroyStillAllowed(t *testing.T) {
	m := loadManifest(t, flociComposeCatalog)
	d := &fakeDriver{}
	compose := runningMongoCompose()
	r := purgeRunner(m, d, compose, "aws")
	results, err := r.Run(
		context.Background(), selectComponents(t, m, "queue", "cache", "mongo"), "aws", "destroy", "000000000000",
		engine.RunOptions{Destroy: engine.DestroyOptions{PurgeState: true}},
	)
	if err != nil {
		t.Fatalf("aws whole-infra purge destroy err = %v, want allowed", err)
	}
	if statusOf(results, "queue") != "destroyed" || statusOf(results, "cache") != "destroyed" || statusOf(results, "mongo") != "destroyed" {
		t.Errorf("results = %+v, want queue, cache and mongo destroyed", results)
	}
	if len(compose.calls) != 0 {
		t.Errorf("compose should not run on aws: %+v", compose.calls)
	}
	if got := calledStacks(d); len(got) != 1 || got[0] != "infra" {
		t.Errorf("driver stacks = %v, want one infra destroy", got)
	}
}
