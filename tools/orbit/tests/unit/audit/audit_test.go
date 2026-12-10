package audit_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/audit"
	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/manifest"
	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/newrelic"
)

type fakeBoards struct {
	boards []newrelic.Board
	err    error
	calls  int
}

func (f *fakeBoards) LiveBoards(_ context.Context, _, _, _ string) ([]newrelic.Board, error) {
	f.calls++
	return f.boards, f.err
}

func auditRoot(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	for dir, name := range map[string]string{
		"web":             "detectai-web (${environment})",
		"chats":           "detectai-chats (${environment})",
		"payment-webhook": "detectai-payment-webhook (${environment})",
	} {
		path := filepath.Join(root, "dashboards", dir, "prod.tftpl")
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(`{"name": "`+name+`"}`), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func auditStack(root string) manifest.Stack {
	return manifest.Stack{Name: "observability", Slug: "observability", TerraformRoot: root}
}

func auditEnv() map[string]string {
	return map[string]string{
		"TF_VAR_newrelic_api_key":    "NRAK-key",
		"TF_VAR_newrelic_account_id": "123456",
	}
}

func managed(id, name string) newrelic.Board {
	return newrelic.Board{ID: id, Name: name, TerraformManaged: true}
}

func TestAuditClean(t *testing.T) {
	boards := &fakeBoards{boards: []newrelic.Board{
		managed("g1", "detectai-web (prod)"),
		managed("g2", "detectai-chats (prod)"),
		managed("g3", "detectai-payment-webhook (prod)"),
		{ID: "g4", Name: "Someone elses board"},
	}}
	notes, err := audit.New(boards).Check(context.Background(), auditStack(auditRoot(t)), auditEnv())
	if err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(notes, "\n")
	if !strings.Contains(joined, "audit: clean — 3 boards") {
		t.Errorf("notes = %v", notes)
	}
	if !strings.Contains(joined, "warning: board not managed by this stack: Someone elses board") {
		t.Errorf("notes missing the unmanaged warning: %v", notes)
	}
}

func TestAuditFailures(t *testing.T) {
	boards := &fakeBoards{boards: []newrelic.Board{
		managed("g1", "detectai-web (prod)"),
		managed("g1-copy", "detectai-web (prod)"),
		managed("g9", "detectai-legacy (prod)"),
	}}
	notes, err := audit.New(boards).Check(context.Background(), auditStack(auditRoot(t)), auditEnv())
	if err == nil {
		t.Fatal("audit should fail on duplicates, missing and unexpected boards")
	}
	for _, want := range []string{
		`duplicated board "detectai-web (prod)" (2 copies: g1, g1-copy)`,
		`missing declared board "detectai-chats (prod)"`,
		`missing declared board "detectai-payment-webhook (prod)"`,
		`unexpected terraform-managed board "detectai-legacy (prod)"`,
	} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("err = %v, want %q", err, want)
		}
	}
	if len(notes) == 0 {
		t.Error("warnings should still be returned alongside the failure")
	}
}

func TestAuditSkipsStacksWithoutDashboards(t *testing.T) {
	boards := &fakeBoards{err: errors.New("should not be called")}
	notes, err := audit.New(boards).Check(context.Background(), manifest.Stack{Name: "infra"}, auditEnv())
	if err != nil || len(notes) == 0 {
		t.Fatalf("notes = %v, err = %v, want an explicit skip note", notes, err)
	}
	if boards.calls != 0 {
		t.Errorf("no live call expected for a stack without dashboards: %d", boards.calls)
	}
}

func TestAuditObservabilityWithoutTemplatesErrors(t *testing.T) {
	boards := &fakeBoards{}
	_, err := audit.New(boards).Check(context.Background(), manifest.Stack{Name: "observability", Slug: "observability", TerraformRoot: t.TempDir()}, auditEnv())
	if err == nil {
		t.Fatal("observability stack with no dashboard templates must error, not pass vacuously")
	}
	if boards.calls != 0 {
		t.Errorf("no live call expected: %d", boards.calls)
	}
}
