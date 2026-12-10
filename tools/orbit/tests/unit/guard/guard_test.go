package guard_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/guard"
	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/manifest"
)

type fakeBoards struct {
	names   []string
	err     error
	calls   int
	apiKey  string
	account string
}

func (f *fakeBoards) LiveBoardNames(_ context.Context, apiKey, region, accountID string) ([]string, error) {
	f.calls++
	f.apiKey = apiKey
	f.account = accountID
	return f.names, f.err
}

func guardRoot(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	for _, item := range []struct{ dir, name string }{
		{"web", "detectai-web (${environment})"},
		{"chats", "detectai-chats (${environment})"},
		{"payment-webhook", "detectai-payment-webhook (${environment})"},
	} {
		dir := filepath.Join(root, "dashboards", item.dir)
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		content := fmt.Sprintf(`{"name": "%s"}`, item.name)
		if err := os.WriteFile(filepath.Join(dir, "prod.tftpl"), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func guardStack(root string) manifest.Stack {
	return manifest.Stack{Name: "observability", Slug: "observability", TerraformRoot: root}
}

func guardEnv() map[string]string {
	return map[string]string{
		"TF_VAR_newrelic_api_key":    "NRAK-key",
		"TF_VAR_newrelic_account_id": "123456",
	}
}

func createLine(module string) string {
	return fmt.Sprintf("  # module.dashboards.module.%s.newrelic_one_dashboard_json.board will be created", module)
}

func TestNoCreatesSkipsTheLiveCheck(t *testing.T) {
	boards := &fakeBoards{names: []string{"detectai-web (prod)"}}
	notes, err := (&guard.PlanGuard{Boards: boards}).Check(
		context.Background(), guardStack(guardRoot(t)), guardEnv(), "  # module.dashboards.module.web.board would be updated",
	)
	if err != nil || len(notes) != 0 {
		t.Fatalf("notes = %v, err = %v", notes, err)
	}
	if boards.calls != 0 {
		t.Errorf("live check should be skipped: %d calls", boards.calls)
	}
}

func TestLiveBoardWouldBeDuplicated(t *testing.T) {
	boards := &fakeBoards{names: []string{"detectai-web (prod)", "detectai-chats (prod)"}}
	g := &guard.PlanGuard{Boards: boards}
	_, err := g.Check(context.Background(), guardStack(guardRoot(t)), guardEnv(), createLine("web"))
	if err == nil || !strings.Contains(err.Error(), "detectai-web (prod)") {
		t.Fatalf("err = %v, want the duplicated board name", err)
	}
	if boards.apiKey != "NRAK-key" || boards.account != "123456" {
		t.Errorf("credentials = %q / %q", boards.apiKey, boards.account)
	}
}

func TestClearGuardReportsNote(t *testing.T) {
	boards := &fakeBoards{names: []string{"detectai-chats (prod)"}}
	notes, err := (&guard.PlanGuard{Boards: boards}).Check(
		context.Background(), guardStack(guardRoot(t)), guardEnv(), createLine("web"),
	)
	if err != nil {
		t.Fatal(err)
	}
	if len(notes) != 1 || !strings.Contains(notes[0], "no live board would be duplicated") {
		t.Fatalf("notes = %v", notes)
	}
}

func TestAnsiCodesAreIgnored(t *testing.T) {
	boards := &fakeBoards{}
	notes, err := (&guard.PlanGuard{Boards: boards}).Check(
		context.Background(), guardStack(guardRoot(t)), guardEnv(),
		"\x1b[32m"+createLine("chats")+"\x1b[0m",
	)
	if err != nil || len(notes) != 1 || boards.calls != 1 {
		t.Fatalf("notes = %v, err = %v, calls = %d", notes, err, boards.calls)
	}
}

func TestMissingApiKeyFails(t *testing.T) {
	boards := &fakeBoards{}
	_, err := (&guard.PlanGuard{Boards: boards}).Check(
		context.Background(), guardStack(guardRoot(t)), map[string]string{}, createLine("web"),
	)
	if err == nil || !strings.Contains(err.Error(), "NEW_RELIC_API_KEY") {
		t.Fatalf("err = %v", err)
	}
	if boards.calls != 0 {
		t.Errorf("no live check without a key: %d calls", boards.calls)
	}
}

func TestStackWithoutDashboardsFailsClosedOnCreates(t *testing.T) {
	boards := &fakeBoards{}
	if notes, err := (&guard.PlanGuard{Boards: boards}).Check(
		context.Background(), manifest.Stack{Name: "infra"}, guardEnv(), "No changes.",
	); err != nil || len(notes) != 0 {
		t.Fatalf("no-create plan should be a no-op: notes = %v, err = %v", notes, err)
	}
	_, err := (&guard.PlanGuard{Boards: boards}).Check(
		context.Background(), manifest.Stack{Name: "infra"}, guardEnv(), createLine("web"),
	)
	if err == nil || !strings.Contains(err.Error(), "no declared template") {
		t.Fatalf("err = %v, want unaccounted-create refusal", err)
	}
	if boards.calls != 0 {
		t.Errorf("live check should not run for unaccounted creates: %d calls", boards.calls)
	}
}

func TestUnknownModuleFailsClosed(t *testing.T) {
	boards := &fakeBoards{}
	_, err := (&guard.PlanGuard{Boards: boards}).Check(
		context.Background(), guardStack(guardRoot(t)), guardEnv(), createLine("something_else"),
	)
	if err == nil || !strings.Contains(err.Error(), "something_else") {
		t.Fatalf("err = %v, want unaccounted module refused by name", err)
	}
	if boards.calls != 0 {
		t.Errorf("live check should not run for unaccounted creates: %d calls", boards.calls)
	}
}
