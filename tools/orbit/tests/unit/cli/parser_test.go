package cli_test

import (
	"strings"
	"testing"
)

func TestCheckRejectsPositionalTargets(t *testing.T) {
	h := newHarness(t)
	if code := h.run("check", "db"); code != 2 {
		t.Fatalf("code = %d, want 2 for check with a target (stderr = %s)", code, h.stderr.String())
	}
}

func TestVerbHelpPrintsUsage(t *testing.T) {
	h := newHarness(t)
	if code := h.run("plan", "--help"); code != 0 {
		t.Fatalf("code = %d, want 0 (stderr = %s)", code, h.stderr.String())
	}
	if !strings.Contains(h.stdout.String(), "verbs:") {
		t.Errorf("stdout = %q, want usage", h.stdout.String())
	}
}

func TestFlagParserRejectsEmptyAndFlagLikeValues(t *testing.T) {
	for _, args := range [][]string{
		{"plan", "--plane=", "db"},
		{"plan", "--plane", "--yes", "db"},
		{"plan", "-plane", "aws", "db"},
	} {
		h := newHarness(t)
		if code := h.run(args...); code != 2 {
			t.Errorf("args %v: code = %d, want 2 (stderr = %s)", args, code, h.stderr.String())
		}
		if len(h.runner.calls) != 0 {
			t.Errorf("args %v: runner should not run", args)
		}
	}
}

func TestFlagTerminatorTreatsRestAsPositional(t *testing.T) {
	h := newHarness(t)
	h.deps.Approval = fakeApproval{needs: false}
	if code := h.run("plan", "--", "db"); code != 0 {
		t.Fatalf("code = %d (stderr = %s)", code, h.stderr.String())
	}
	if len(h.runner.calls) != 1 {
		t.Fatalf("runner calls = %+v, want one plan for db", h.runner.calls)
	}
}
