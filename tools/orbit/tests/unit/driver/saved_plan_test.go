package driver_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/driver"
	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/manifest"
)

func TestPlanSavesOutFileAndApplyUsesIt(t *testing.T) {
	planOut := filepath.Join(t.TempDir(), "saved.tfplan")
	if err := os.WriteFile(planOut, []byte("plan-bytes"), 0o600); err != nil {
		t.Fatal(err)
	}
	runner := &fakeRunner{results: []driver.Result{{}, {Stdout: "planned"}, {}, {}}}
	d := driver.NewTerraform(runner)
	stack := manifest.Stack{Name: "svc", TerraformRoot: "terraform"}
	opts := driver.Options{Backend: testBackend(), PlanOut: planOut, Targets: []string{"module.x[0]"}}

	if _, err := d.Plan(context.Background(), stack, opts); err != nil {
		t.Fatal(err)
	}
	planCall := runner.calls[1]
	foundOut := false
	for _, arg := range planCall.args {
		if arg == "-out="+planOut {
			foundOut = true
		}
	}
	if !foundOut {
		t.Fatalf("plan args = %v, want -out=%s", planCall.args, planOut)
	}

	if _, err := d.Apply(context.Background(), stack, opts); err != nil {
		t.Fatal(err)
	}
	applyCall := runner.calls[3]
	joined := strings.Join(applyCall.args, " ")
	if !strings.Contains(joined, planOut) {
		t.Fatalf("apply args = %v, want saved plan path", applyCall.args)
	}
	if strings.Contains(joined, "-auto-approve") || strings.Contains(joined, "-target=") {
		t.Fatalf("saved-plan apply must not re-plan or target: %v", applyCall.args)
	}
}

func TestApplyWithMissingSavedPlanErrorsInsteadOfReplanning(t *testing.T) {
	planOut := filepath.Join(t.TempDir(), "missing.tfplan")
	runner := &fakeRunner{results: []driver.Result{{}, {}}}
	d := driver.NewTerraform(runner)
	stack := manifest.Stack{Name: "svc", TerraformRoot: "terraform"}
	opts := driver.Options{Backend: testBackend(), PlanOut: planOut}

	if _, err := d.Apply(context.Background(), stack, opts); err == nil {
		t.Fatal("apply with a missing saved plan must error, not fall back to a fresh plan")
	}
	// Only the init call may have run; no apply verb call.
	if len(runner.calls) != 1 {
		t.Fatalf("runner calls = %v, want init only", runner.calls)
	}
}
