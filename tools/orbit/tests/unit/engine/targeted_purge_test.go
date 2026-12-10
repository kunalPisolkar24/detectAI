package engine_test

import (
	"context"
	"strings"
	"testing"

	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/engine"
	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/manifest"
	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/state"
	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/values"
)

const twoModuleCatalog = `version: 1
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
