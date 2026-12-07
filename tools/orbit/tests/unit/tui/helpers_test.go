package tui_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"charm.land/bubbles/v2/spinner"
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
layers:
  - name: infra
    stacks:
      - name: first
        slug: first
        driver: terraform
    components:
      - {id: first, label: First, stack: first}
  - name: secrets
    stacks:
      - name: second
        slug: second
        driver: terraform
    components:
      - {id: second, label: Second, stack: second}
`

type fakeRunner struct {
	components []string
	plane      string
	verb       string
	account    string
	results    []engine.Result
}

func (f *fakeRunner) Run(_ context.Context, components []manifest.Component, plane, verb, account string) ([]engine.Result, error) {
	for _, component := range components {
		f.components = append(f.components, component.ID)
	}
	f.plane, f.verb, f.account = plane, verb, account
	return f.results, nil
}

type carrierCheck struct {
	plane  string
	stacks []string
}

type carrierPrepare struct {
	plane, account, serial, token string
	stacks                        []string
}

type fakeCarrier struct {
	account    string
	serial     string
	needsToken bool
	checkErr   error
	prepareErr error
	checks     []carrierCheck
	prepares   []carrierPrepare
}

func (f *fakeCarrier) Check(_ context.Context, stacks []manifest.Stack, plane string) (string, string, bool, error) {
	names := make([]string, 0, len(stacks))
	for _, stack := range stacks {
		names = append(names, stack.Name)
	}
	f.checks = append(f.checks, carrierCheck{plane: plane, stacks: names})
	if f.checkErr != nil {
		return "", "", false, f.checkErr
	}
	account := f.account
	if account == "" {
		account = "000000000000"
	}
	return account, f.serial, f.needsToken, nil
}

func (f *fakeCarrier) Prepare(_ context.Context, stacks []manifest.Stack, plane, account, serial, token string) error {
	names := make([]string, 0, len(stacks))
	for _, stack := range stacks {
		names = append(names, stack.Name)
	}
	f.prepares = append(f.prepares, carrierPrepare{
		plane: plane, account: account, serial: serial, token: token, stacks: names,
	})
	return f.prepareErr
}

type fakePreflight struct {
	notes []string
	err   error
	calls []string
}

func (f *fakePreflight) Check(_ context.Context, stacks []manifest.Stack, plane string) ([]string, error) {
	for _, stack := range stacks {
		f.calls = append(f.calls, plane+"/"+stack.Name)
	}
	return f.notes, f.err
}

type fakeApproval struct {
	needs        bool
	confirmed    bool
	confirmCalls int
}

func (f *fakeApproval) NeedsConfirmation(_ string, _ manifest.Stack) bool {
	return f.needs
}

func (f *fakeApproval) Confirm() {
	f.confirmed = true
	f.confirmCalls++
}

func loadCatalogContent(t *testing.T, content string) *manifest.Manifest {
	t.Helper()
	path := filepath.Join(t.TempDir(), "orbit.yaml")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	m, err := manifest.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func loadCatalog(t *testing.T) *manifest.Manifest {
	t.Helper()
	return loadCatalogContent(t, catalog)
}

func key(code rune) tea.KeyPressMsg {
	return tea.KeyPressMsg{Code: code}
}

func textKey(r rune) tea.KeyPressMsg {
	return tea.KeyPressMsg{Code: r, Text: string(r)}
}

func drainCmd(t *testing.T, app *tui.Model, cmd tea.Cmd) *tui.Model {
	t.Helper()
	if cmd == nil {
		return app
	}
	msg := cmd()
	if _, ok := msg.(spinner.TickMsg); ok {
		return app
	}
	if batch, ok := msg.(tea.BatchMsg); ok {
		for _, sub := range batch {
			app = drainCmd(t, app, sub)
		}
		return app
	}
	if msg == nil {
		return app
	}
	app, next := press(t, app, msg)
	return drainCmd(t, app, next)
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
