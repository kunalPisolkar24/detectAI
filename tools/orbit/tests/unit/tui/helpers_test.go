package tui_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/engine"
	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/manifest"
	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/tui"
)

const catalog = `version: 1
planes:
  floci: {}
  aws: {}
  dev: {}
stacks:
  - name: first
    slug: first
    driver: terraform
  - name: second
    slug: second
    driver: terraform
`

type fakeRunner struct {
	stacks  []string
	plane   string
	verb    string
	account string
	results []engine.Result
}

func (f *fakeRunner) Run(_ context.Context, stacks []manifest.Stack, plane, verb, account string) ([]engine.Result, error) {
	for _, stack := range stacks {
		f.stacks = append(f.stacks, stack.Name)
	}
	f.plane, f.verb, f.account = plane, verb, account
	return f.results, nil
}

type fakeAccountResolver struct {
	account string
	err     error
	planes  []string
}

func (f *fakeAccountResolver) Resolve(_ context.Context, plane string) (string, error) {
	f.planes = append(f.planes, plane)
	if f.err != nil {
		return "", f.err
	}
	if f.account != "" {
		return f.account, nil
	}
	return "000000000000", nil
}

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

func key(code rune) tea.KeyPressMsg {
	return tea.KeyPressMsg{Code: code}
}

func press(t *testing.T, app *tui.Model, msg tea.Msg) (*tui.Model, tea.Cmd) {
	t.Helper()
	updated, cmd := app.Update(msg)
	next, ok := updated.(*tui.Model)
	if !ok {
		t.Fatalf("Update returned %T, want *tui.Model", updated)
	}
	return next, cmd
}
