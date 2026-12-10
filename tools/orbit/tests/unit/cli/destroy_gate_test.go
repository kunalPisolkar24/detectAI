package cli_test

import (
	"strings"
	"testing"

	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/manifest"
)

type recordingApproval struct {
	needsCalls int
	confirms   []string
}

func (f *recordingApproval) NeedsConfirmation(_ string, _ manifest.Stack) bool { return false }

func (f *recordingApproval) ConfirmFor(verb, plane string, stacks []manifest.Stack) {
	for _, stack := range stacks {
		f.confirms = append(f.confirms, verb+" "+plane+"/"+stack.Name)
	}
}

func TestDestroyRequiresYes(t *testing.T) {
	h := newHarness(t)
	if code := h.run("destroy", "--plane", "floci", "db"); code != 2 {
		t.Fatalf("code = %d, want 2 (stderr = %s)", code, h.stderr.String())
	}
	if len(h.runner.calls) != 0 {
		t.Errorf("runner should not run without --yes: %+v", h.runner.calls)
	}
	if !strings.Contains(h.stderr.String(), "--yes") {
		t.Errorf("stderr = %q, want --yes hint", h.stderr.String())
	}
}

func TestDestroyWithYesConfirmsApproval(t *testing.T) {
	h := newHarness(t)
	approval := &recordingApproval{}
	h.deps.Approval = approval
	if code := h.run("destroy", "--yes", "--plane", "floci", "db"); code != 0 {
		t.Fatalf("code = %d (stderr = %s)", code, h.stderr.String())
	}
	if len(h.runner.calls) != 1 || h.runner.calls[0].verb != "destroy" {
		t.Fatalf("runner calls = %+v, want one destroy", h.runner.calls)
	}
	if len(approval.confirms) != 1 || approval.confirms[0] != "destroy floci/infra" {
		t.Errorf("approval confirms = %v, want [destroy floci/infra]", approval.confirms)
	}
}

func TestApplyWithYesConfirmsApproval(t *testing.T) {
	h := newHarness(t)
	approval := &recordingApproval{}
	h.deps.Approval = approval
	if code := h.run("apply", "--yes", "--plane", "aws", "db"); code != 0 {
		t.Fatalf("code = %d (stderr = %s)", code, h.stderr.String())
	}
	if len(approval.confirms) != 1 || approval.confirms[0] != "apply aws/infra" {
		t.Errorf("approval confirms = %v, want [apply aws/infra]", approval.confirms)
	}
}

func TestStateRecoverRequiresYes(t *testing.T) {
	h := newHarness(t)
	if code := h.run("state", "recover", "--plane", "floci", "observability"); code != 2 {
		t.Fatalf("code = %d, want 2 (stderr = %s)", code, h.stderr.String())
	}
	if strings.Contains(h.stdout.String(), "recovered") {
		t.Errorf("recover should not run without --yes, stdout = %q", h.stdout.String())
	}

	h2 := newHarness(t)
	approval := &recordingApproval{}
	h2.deps.Approval = approval
	if code := h2.run("state", "recover", "--yes", "--plane", "floci", "observability"); code != 0 {
		t.Fatalf("code = %d (stderr = %s)", code, h2.stderr.String())
	}
	if !strings.Contains(h2.stdout.String(), "recovered") {
		t.Errorf("stdout = %q, want recovery note", h2.stdout.String())
	}
	if len(approval.confirms) != 1 || approval.confirms[0] != "recover floci/observability" {
		t.Errorf("approval confirms = %v, want [recover floci/observability]", approval.confirms)
	}
}
