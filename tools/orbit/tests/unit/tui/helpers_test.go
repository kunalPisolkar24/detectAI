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
	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/secretsverify"
	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/tui"
)

const catalog = `version: 1
project: detectai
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
	runOpts    engine.RunOptions
}

func (f *fakeRunner) Run(_ context.Context, components []manifest.Component, plane, verb, account string, opts ...engine.RunOptions) ([]engine.Result, error) {
	for _, component := range components {
		f.components = append(f.components, component.ID)
	}
	f.plane, f.verb, f.account = plane, verb, account
	if len(opts) > 0 {
		f.runOpts = opts[0]
	}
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

type carrierClear struct {
	plane, account string
	stacks         []string
}

type carrierRefresh struct {
	plane, account, serial, token string
	stacks                        []string
}

type fakeCarrier struct {
	account              string
	serial               string
	needsToken           bool
	needsTokenAfterClear bool
	checkErr             error
	prepareErr           error
	sessionOnlyErr       error
	clearNotes           []string
	clearErr             error
	refreshNotes         []string
	refreshErr           error
	checks               []carrierCheck
	prepares             []carrierPrepare
	sessionOnlyPrepares  []carrierPrepare
	clears               []carrierClear
	refreshes            []carrierRefresh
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
	needsToken := f.needsToken || (f.needsTokenAfterClear && len(f.clears) > 0)
	return account, f.serial, needsToken, nil
}

func (f *fakeCarrier) Refresh(_ context.Context, stacks []manifest.Stack, plane, account, serial, token string) ([]string, error) {
	names := make([]string, 0, len(stacks))
	for _, stack := range stacks {
		names = append(names, stack.Name)
	}
	f.refreshes = append(f.refreshes, carrierRefresh{plane: plane, account: account, serial: serial, token: token, stacks: names})
	if f.refreshErr != nil {
		return nil, f.refreshErr
	}
	if f.refreshNotes != nil {
		return f.refreshNotes, nil
	}
	return []string{"refreshed session"}, nil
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

func (f *fakeCarrier) PrepareSessionOnly(_ context.Context, stacks []manifest.Stack, plane, account, serial, token string) error {
	names := make([]string, 0, len(stacks))
	for _, stack := range stacks {
		names = append(names, stack.Name)
	}
	f.sessionOnlyPrepares = append(f.sessionOnlyPrepares, carrierPrepare{
		plane: plane, account: account, serial: serial, token: token, stacks: names,
	})
	return f.sessionOnlyErr
}

type fakeState struct {
	view         []engine.StackState
	statusErr    error
	backupNotes  []string
	backupErr    error
	restoreNotes []string
	restoreErr   error
	statusCalls  int
	backupCalls  []string
	restoreCalls []restoreCall
	recoverNotes []string
	recoverErr   error
	recoverCalls []string
	verifyRows   []secretsverify.Row
	verifyNotes  []string
	verifyErr    error
	verifyCalls  []string
	dropNotes    []string
	dropErr      error
	dropCalls    []string
}

type restoreCall struct {
	stack string
	path  string
	force bool
}

func (f *fakeState) StateStatus(_ context.Context, _, _ string, _ []manifest.Stack) ([]engine.StackState, error) {
	f.statusCalls++
	return f.view, f.statusErr
}

func (f *fakeState) BackupState(_ context.Context, _, _, stack string) ([]string, error) {
	f.backupCalls = append(f.backupCalls, stack)
	return f.backupNotes, f.backupErr
}

func (f *fakeState) RestoreState(_ context.Context, _, _, stack, path string, force bool) ([]string, error) {
	f.restoreCalls = append(f.restoreCalls, restoreCall{stack: stack, path: path, force: force})
	return f.restoreNotes, f.restoreErr
}

func (f *fakeState) DropSeederState(_ context.Context, _, _, stack string) ([]string, error) {
	f.dropCalls = append(f.dropCalls, stack)
	return f.dropNotes, f.dropErr
}

func (f *fakeState) RecoverState(_ context.Context, _, _, stack string) ([]string, error) {
	f.recoverCalls = append(f.recoverCalls, stack)
	return f.recoverNotes, f.recoverErr
}

func (f *fakeState) VerifyReports(_ context.Context, _, _, stack string) ([]secretsverify.Row, []string, error) {
	f.verifyCalls = append(f.verifyCalls, stack)
	return f.verifyRows, f.verifyNotes, f.verifyErr
}

func (f *fakeCarrier) Clear(_ context.Context, stacks []manifest.Stack, plane, account string) ([]string, error) {
	names := make([]string, 0, len(stacks))
	for _, stack := range stacks {
		names = append(names, stack.Name)
	}
	f.clears = append(f.clears, carrierClear{plane: plane, account: account, stacks: names})
	if f.clearErr != nil {
		return nil, f.clearErr
	}
	if f.clearNotes != nil {
		return f.clearNotes, nil
	}
	return []string{"cleared cached session"}, nil
}

type fakePreflight struct {
	notes []string
	err   error
	calls []string
}

func (f *fakePreflight) Check(_ context.Context, stacks []manifest.Stack, plane, _ string) ([]string, error) {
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

func (f *fakeApproval) ConfirmFor(_ string, _ string, _ []manifest.Stack) {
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
