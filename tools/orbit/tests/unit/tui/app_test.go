package tui_test

import (
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"

	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/engine"
	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/secretsverify"
	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/tui"
)

func runCheck(t *testing.T, app *tui.Model) *tui.Model {
	t.Helper()
	app, cmd := press(t, app, key(tea.KeyEnter))
	if cmd == nil {
		t.Fatal("confirming stacks should start a session check")
	}
	app = drainCmd(t, app, cmd)
	return app
}

func TestNavigationAndSelection(t *testing.T) {
	app := tui.New(loadCatalog(t), &fakeRunner{}, &fakeCarrier{})

	if app.Screen() != "plane" {
		t.Fatalf("screen = %q, want plane", app.Screen())
	}
	app, _ = press(t, app, key(tea.KeyDown))
	app, _ = press(t, app, key(tea.KeyEnter))
	if app.Plane() != "aws" {
		t.Errorf("plane = %q, want aws", app.Plane())
	}
	if app.Screen() != "stacks" {
		t.Fatalf("screen = %q, want stacks", app.Screen())
	}

	app, _ = press(t, app, key(tea.KeySpace))
	selected := app.Selection()
	if len(selected) != 1 || selected[0] != "first" {
		t.Fatalf("selection = %v, want [first]", selected)
	}
	app, _ = press(t, app, key(tea.KeySpace))
	if len(app.Selection()) != 0 {
		t.Errorf("space should toggle off: %v", app.Selection())
	}
	app, _ = press(t, app, key(tea.KeyDown))
	app, _ = press(t, app, key(tea.KeySpace))
	app = runCheck(t, app)
	if app.Screen() != "verb" {
		t.Errorf("screen = %q, want verb", app.Screen())
	}
}

func TestRunShowsCompletion(t *testing.T) {
	runner := &fakeRunner{results: []engine.Result{{Stack: "first", Status: "applied"}}}
	carrier := &fakeCarrier{account: "123456789012", serial: "arn:aws:iam::123456789012:mfa/alice"}
	app := tui.New(loadCatalog(t), runner, carrier)
	app, _ = press(t, app, key(tea.KeyDown))
	app, _ = press(t, app, key(tea.KeyEnter))
	app, _ = press(t, app, key(tea.KeySpace))
	app = runCheck(t, app)
	app, _ = press(t, app, key(tea.KeyDown))
	app, _ = press(t, app, key(tea.KeyDown))

	app, _ = press(t, app, key(tea.KeyEnter))
	if app.Screen() != "destroy-options" {
		t.Fatalf("screen after choosing destroy = %q, want destroy-options", app.Screen())
	}
	app, cmd := press(t, app, key(tea.KeyEnter))
	if cmd == nil {
		t.Fatal("submitting destroy options should start a run")
	}
	app = drainCmd(t, app, cmd)

	if app.Screen() != "run" {
		t.Errorf("screen = %q, want run", app.Screen())
	}
	if len(app.Results()) != 1 || app.Results()[0].Stack != "first" {
		t.Errorf("results = %+v", app.Results())
	}
	if runner.plane != "aws" || runner.verb != "destroy" {
		t.Errorf("runner got plane=%q verb=%q", runner.plane, runner.verb)
	}
	if len(runner.components) != 1 || runner.components[0] != "first" {
		t.Errorf("runner got components %v", runner.components)
	}
	if runner.account != "123456789012" {
		t.Errorf("account = %q", runner.account)
	}
	if len(carrier.checks) != 1 || carrier.checks[0].plane != "aws" {
		t.Errorf("carrier checks = %+v", carrier.checks)
	}
	if len(carrier.prepares) != 0 || len(carrier.sessionOnlyPrepares) != 1 || carrier.sessionOnlyPrepares[0].account != "123456789012" {
		t.Errorf("destroy should session-prepare, never converge: prepares=%+v sessionOnly=%+v", carrier.prepares, carrier.sessionOnlyPrepares)
	}
	if view := app.View().Content; !strings.Contains(view, "destroy completed successfully") {
		t.Errorf("run view does not show completion: %q", view)
	}
}

func TestRunOutputEventShowsPhaseWordWhileRunning(t *testing.T) {
	runner := &fakeRunner{results: []engine.Result{{Component: "first", Status: "planned"}}}
	app := tui.New(loadCatalog(t), runner, &fakeCarrier{})
	app, _ = press(t, app, key(tea.KeyEnter))
	app, _ = press(t, app, key(tea.KeySpace))
	app = runCheck(t, app)
	app, _ = press(t, app, key(tea.KeyEnter))
	if app.Screen() != "run" {
		t.Fatalf("screen = %q, want run", app.Screen())
	}

	app, _ = press(t, app, engine.Event{Type: "start", Components: []string{"first"}})
	app, _ = press(t, app, engine.Event{Type: "output", Component: "first", Line: "building"})
	if view := app.View().Content; !strings.Contains(view, "building") {
		t.Errorf("running view should show the phase word: %q", view)
	}

	app, _ = press(t, app, engine.Event{Type: "done", Result: engine.Result{Component: "first", Status: "planned"}})
	if view := app.View().Content; strings.Contains(view, "building") {
		t.Errorf("completed view should not keep the phase word: %q", view)
	}
}

func TestRunShowsErrorListUnderFailedRow(t *testing.T) {
	runner := &fakeRunner{results: []engine.Result{{
		Component: "first", Status: "failed",
		Err: errors.New("error: NEW_RELIC_LICENSE_KEY: missing or shorter than 16 chars\nerror: API_KEY: missing or shorter than 16 chars"),
	}}}
	app := tui.New(loadCatalog(t), runner, &fakeCarrier{})
	app, _ = press(t, app, key(tea.KeyEnter))
	app, _ = press(t, app, key(tea.KeySpace))
	app = runCheck(t, app)

	_, cmd := press(t, app, key(tea.KeyEnter))
	app = drainCmd(t, app, cmd)
	view := app.View().Content
	for _, want := range []string{
		"✗ NEW_RELIC_LICENSE_KEY: missing or shorter than 16 chars",
		"✗ API_KEY: missing or shorter than 16 chars",
		"Done — plan finished with errors (1 failed).",
	} {
		if !strings.Contains(view, want) {
			t.Errorf("run view should list %q under the failed row: %q", want, view)
		}
	}
	if strings.Contains(view, "error: NEW_RELIC_LICENSE_KEY") {
		t.Errorf("validation prefixes should be stripped in the error list: %q", view)
	}
	if strings.Contains(view, "first: NEW_RELIC_LICENSE_KEY") {
		t.Errorf("finished summary should not duplicate per-component errors: %q", view)
	}
}

func TestRunRowShowsStateDetail(t *testing.T) {
	runner := &fakeRunner{results: []engine.Result{{Component: "first", Status: "planned", Detail: "first running — no action"}}}
	app := tui.New(loadCatalog(t), runner, &fakeCarrier{})
	app, _ = press(t, app, key(tea.KeyDown))
	app, _ = press(t, app, key(tea.KeyDown))
	app, _ = press(t, app, key(tea.KeyEnter))
	app, _ = press(t, app, key(tea.KeySpace))
	app = runCheck(t, app)
	app, cmd := press(t, app, key(tea.KeyEnter))
	app = drainCmd(t, app, cmd)

	if runner.plane != "dev" || runner.verb != "plan" {
		t.Errorf("runner got plane=%q verb=%q", runner.plane, runner.verb)
	}
	if view := app.View().Content; !strings.Contains(view, "first running — no action") {
		t.Errorf("run view does not show state detail: %q", view)
	}
}

func TestProgressShowsSkippedRow(t *testing.T) {
	events := make(chan engine.Event, 8)
	app := tui.New(loadCatalog(t), &fakeRunner{}, &fakeCarrier{})
	app.SetProgress(events)
	app, _ = press(t, app, key(tea.KeyDown))
	app, _ = press(t, app, key(tea.KeyDown))
	app, _ = press(t, app, key(tea.KeyEnter))
	app, _ = press(t, app, key(tea.KeySpace))
	app = runCheck(t, app)
	app, _ = press(t, app, key(tea.KeyEnter))
	app, _ = press(t, app, engine.Event{Type: "done", Result: engine.Result{
		Component: "first", Status: "skipped", Detail: "first running — no action",
	}})

	view := app.View().Content
	if !strings.Contains(view, "first running — no action") {
		t.Errorf("skipped row should stay visible: %q", view)
	}
	if !strings.Contains(view, "1/1") {
		t.Errorf("progress count did not advance on skip: %q", view)
	}
}

func TestCheckErrorSurfaces(t *testing.T) {
	carrier := &fakeCarrier{checkErr: errors.New("no AWS identity")}
	app := tui.New(loadCatalog(t), &fakeRunner{}, carrier)
	app, _ = press(t, app, key(tea.KeyEnter))
	app, _ = press(t, app, key(tea.KeySpace))
	app = runCheck(t, app)

	if app.Screen() != "check" {
		t.Errorf("screen = %q, want check (error surface, not a dummy run screen)", app.Screen())
	}
	if view := app.View().Content; !strings.Contains(view, "no AWS identity") {
		t.Errorf("check view does not show the check error: %q", view)
	} else if strings.Contains(view, "0/0") {
		t.Errorf("check error view should not render a fake 0/0 run: %q", view)
	}
	if len(carrier.prepares) != 0 {
		t.Errorf("prepare should not run after a failed check: %+v", carrier.prepares)
	}
}

func TestMFAPromptFlowsIntoPrepare(t *testing.T) {
	carrier := &fakeCarrier{
		account:    "123456789012",
		serial:     "arn:aws:iam::123456789012:mfa/alice",
		needsToken: true,
	}
	app := tui.New(loadCatalog(t), &fakeRunner{}, carrier)
	app, _ = press(t, app, key(tea.KeyEnter))
	app, _ = press(t, app, key(tea.KeySpace))
	app = runCheck(t, app)

	if app.Screen() != "mfa" {
		t.Fatalf("screen = %q, want mfa", app.Screen())
	}
	if view := app.View().Content; !strings.Contains(view, "MFA code for alice") || strings.Contains(view, "arn:aws:iam::123456789012:mfa/alice") {
		t.Errorf("MFA screen should show the lean username, not the full serial ARN: %q", view)
	}
	for _, digit := range "123456" {
		app, _ = press(t, app, textKey(rune(digit)))
	}
	app, submit := press(t, app, key(tea.KeyEnter))
	app = drainCmd(t, app, submit)
	if app.Screen() != "verb" {
		t.Fatalf("screen after submitting MFA = %q, want verb", app.Screen())
	}
	if app.Token() != "123456" {
		t.Errorf("token = %q, want 123456", app.Token())
	}

	app, cmd := press(t, app, key(tea.KeyEnter))
	_ = drainCmd(t, app, cmd)
	if len(carrier.sessionOnlyPrepares) != 1 {
		t.Fatalf("session-only prepares = %+v", carrier.sessionOnlyPrepares)
	}
	if carrier.sessionOnlyPrepares[0].token != "123456" || carrier.sessionOnlyPrepares[0].serial != carrier.serial {
		t.Errorf("prepare = %+v", carrier.sessionOnlyPrepares[0])
	}
}

func TestPrepareErrorSurfaces(t *testing.T) {
	carrier := &fakeCarrier{sessionOnlyErr: errors.New("assume denied")}
	app := tui.New(loadCatalog(t), &fakeRunner{}, carrier)
	app, _ = press(t, app, key(tea.KeyEnter))
	app, _ = press(t, app, key(tea.KeySpace))
	app = runCheck(t, app)

	app, cmd := press(t, app, key(tea.KeyEnter))
	app = drainCmd(t, app, cmd)
	if app.Screen() != "run" {
		t.Errorf("screen = %q, want run", app.Screen())
	}
	if view := app.View().Content; !strings.Contains(view, "assume denied") {
		t.Errorf("run view does not show the prepare error: %q", view)
	}
}

func TestEscapeGoesBack(t *testing.T) {
	app := tui.New(loadCatalog(t), &fakeRunner{}, &fakeCarrier{})
	app, _ = press(t, app, key(tea.KeyEnter))
	app, _ = press(t, app, key(tea.KeySpace))
	app = runCheck(t, app)
	if app.Screen() != "verb" {
		t.Fatalf("screen = %q, want verb", app.Screen())
	}
	app, _ = press(t, app, key(tea.KeyEsc))
	if app.Screen() != "stacks" {
		t.Errorf("screen after esc = %q, want stacks", app.Screen())
	}
}

func cmdQuits(cmd tea.Cmd) bool {
	if cmd == nil {
		return false
	}
	msg := cmd()
	if _, ok := msg.(tea.QuitMsg); ok {
		return true
	}
	v := reflect.ValueOf(msg)
	if v.Kind() != reflect.Slice {
		return false
	}
	for i := 0; i < v.Len(); i++ {
		if sub, ok := v.Index(i).Interface().(tea.Cmd); ok && cmdQuits(sub) {
			return true
		}
	}
	return false
}

func drainConfirm(t *testing.T, app *tui.Model, cmd tea.Cmd) (*tui.Model, tea.Cmd) {
	t.Helper()
	if cmd == nil {
		return app, nil
	}
	msg := cmd()
	if _, ok := msg.(tea.QuitMsg); ok {
		return app, cmd
	}
	v := reflect.ValueOf(msg)
	if v.Kind() == reflect.Slice {
		for i := 0; i < v.Len(); i++ {
			if sub, ok := v.Index(i).Interface().(tea.Cmd); ok {
				app, last := drainConfirm(t, app, sub)
				if last != nil {
					return app, last
				}
			}
		}
		return app, nil
	}
	if msg == nil {
		return app, nil
	}
	app, next := press(t, app, msg)
	return drainConfirm(t, app, next)
}

// advanceConfirm steps a huh confirmation until it completes, returning
// the command that completion produced without executing it, so callers
// can observe the busy state that command sets up.
func advanceConfirm(t *testing.T, app *tui.Model, cmd tea.Cmd) (*tui.Model, tea.Cmd) {
	t.Helper()
	for cmd != nil && app.Screen() == "confirm" {
		msg := cmd()
		if msg == nil {
			return app, nil
		}
		if batch, ok := msg.(tea.BatchMsg); ok {
			for _, sub := range batch {
				if sub == nil {
					continue
				}
				subMsg := sub()
				if subMsg == nil {
					continue
				}
				app, cmd = press(t, app, subMsg)
				if app.Screen() != "confirm" {
					return app, cmd
				}
			}
			continue
		}
		app, cmd = press(t, app, msg)
	}
	return app, cmd
}

func openQuitConfirm(t *testing.T, app *tui.Model) *tui.Model {
	t.Helper()
	app, cmd := press(t, app, key('q'))
	if app.Screen() != "quit" {
		t.Fatalf("screen after q = %q, want quit", app.Screen())
	}
	if cmdQuits(cmd) {
		t.Fatal("q must not quit before confirmation")
	}
	app, _ = drainConfirm(t, app, cmd)
	return app
}

func TestQuitCommand(t *testing.T) {
	app := openQuitConfirm(t, tui.New(loadCatalog(t), &fakeRunner{}, &fakeCarrier{}))
	app, cmd := press(t, app, textKey('y'))
	_, last := drainConfirm(t, app, cmd)
	if !cmdQuits(last) {
		t.Error("affirming the confirmation should quit")
	}
}

func TestQuitConfirmCancel(t *testing.T) {
	app := tui.New(loadCatalog(t), &fakeRunner{}, &fakeCarrier{})
	app, _ = press(t, app, key(tea.KeyEnter))
	app = openQuitConfirm(t, app)
	app, cmd := press(t, app, textKey('n'))
	app, _ = drainConfirm(t, app, cmd)
	if app.Screen() != "stacks" {
		t.Errorf("screen after cancel = %q, want stacks", app.Screen())
	}
}

func TestQuitConfirmEscape(t *testing.T) {
	app := tui.New(loadCatalog(t), &fakeRunner{}, &fakeCarrier{})
	app = openQuitConfirm(t, app)
	app, cmd := press(t, app, key(tea.KeyEsc))
	app, _ = drainConfirm(t, app, cmd)
	if app.Screen() != "plane" {
		t.Errorf("screen after esc = %q, want plane", app.Screen())
	}
}

func TestCtrlCQuitsDirectly(t *testing.T) {
	app := tui.New(loadCatalog(t), &fakeRunner{}, &fakeCarrier{})
	_, cmd := press(t, app, tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl})
	if !cmdQuits(cmd) {
		t.Error("ctrl+c should quit without confirmation")
	}
}

func TestProgressViewTracksEvents(t *testing.T) {
	events := make(chan engine.Event, 8)
	app := tui.New(loadCatalog(t), &fakeRunner{}, &fakeCarrier{})
	app.SetProgress(events)
	app, _ = press(t, app, key(tea.KeyEnter))
	app, _ = press(t, app, key(tea.KeySpace))
	app = runCheck(t, app)
	app, _ = press(t, app, key(tea.KeyEnter))

	app, _ = press(t, app, engine.Event{Type: "start", Components: []string{"first"}})
	view := app.View().Content
	if !strings.Contains(view, "running") {
		t.Errorf("progress view does not show running state: %q", view)
	}
	app, _ = press(t, app, spinner.TickMsg{})
	if app.Screen() != "run" {
		t.Fatalf("screen after spinner tick = %q, want run", app.Screen())
	}

	app, _ = press(t, app, engine.Event{Type: "done", Result: engine.Result{Component: "first", Status: "applied"}})
	view = app.View().Content
	if !strings.Contains(view, "✓") || !strings.Contains(view, "1/1") {
		t.Errorf("progress view does not show completion: %q", view)
	}

	app, _ = press(t, app, engine.Event{
		Type: "complete", Results: []engine.Result{{Component: "first", Status: "applied"}},
	})
	if app.Screen() != "run" {
		t.Errorf("screen after complete = %q, want run", app.Screen())
	}
	if view := app.View().Content; !strings.Contains(view, "plan completed successfully") {
		t.Errorf("run view does not show completion: %q", view)
	}
}

func TestProgressViewGroupsByLayerAndShowsSkipped(t *testing.T) {
	events := make(chan engine.Event, 8)
	app := tui.New(loadCatalog(t), &fakeRunner{}, &fakeCarrier{})
	app.SetProgress(events)
	app, _ = press(t, app, key(tea.KeyEnter))
	app, _ = press(t, app, key(tea.KeySpace))
	app, _ = press(t, app, key(tea.KeyDown))
	app, _ = press(t, app, key(tea.KeySpace))
	app = runCheck(t, app)
	app, _ = press(t, app, key(tea.KeyEnter))

	app, _ = press(t, app, engine.Event{Type: "start", Components: []string{"first", "second"}})
	app, _ = press(t, app, engine.Event{Type: "done", Result: engine.Result{Component: "first", Status: "skipped"}})
	view := app.View().Content
	if !strings.Contains(view, "skipped") {
		t.Errorf("progress view should show a skipped component: %q", view)
	}
	if !strings.Contains(view, "1/2") {
		t.Errorf("progress count did not advance on skip: %q", view)
	}
}

func TestCompletionShowsSkipped(t *testing.T) {
	runner := &fakeRunner{results: []engine.Result{
		{Component: "first", Status: "applied"},
		{Component: "second", Status: "skipped"},
	}}
	app := tui.New(loadCatalog(t), runner, &fakeCarrier{})
	app, _ = press(t, app, key(tea.KeyEnter))
	app, _ = press(t, app, key(tea.KeySpace))
	app, _ = press(t, app, key(tea.KeyDown))
	app, _ = press(t, app, key(tea.KeySpace))
	app = runCheck(t, app)
	app, cmd := press(t, app, key(tea.KeyEnter))
	app = drainCmd(t, app, cmd)

	view := app.View().Content
	if !strings.Contains(view, "skipped") {
		t.Errorf("run view should show a skipped component: %q", view)
	}
	if !strings.Contains(view, "plan completed successfully") {
		t.Errorf("run view does not show completion: %q", view)
	}
}

func TestDependencyAutoSelection(t *testing.T) {
	const depsCatalog = `version: 1
project: detectai
planes: {floci: {}, aws: {}, dev: {}}
layers:
  - name: infra
    stacks:
      - {name: db, slug: db, driver: terraform}
    components:
      - {id: db, label: DB, stack: db}
  - name: deployment
    planes: [dev]
    stacks:
      - {name: app, slug: app, driver: terraform}
    components:
      - {id: app, label: App, stack: app, depends_on: [db]}
`
	app := tui.New(loadCatalogContent(t, depsCatalog), &fakeRunner{}, &fakeCarrier{})
	app, _ = press(t, app, key(tea.KeyDown))
	app, _ = press(t, app, key(tea.KeyDown))
	app, _ = press(t, app, key(tea.KeyEnter))
	app, _ = press(t, app, key(tea.KeyDown))
	app, _ = press(t, app, key(tea.KeySpace))

	selected := app.Selection()
	if len(selected) != 2 || selected[0] != "app" || selected[1] != "db" {
		t.Fatalf("selection = %v, want [app db]", selected)
	}
	if view := app.View().Content; !strings.Contains(view, "[deps: db]") {
		t.Errorf("view does not mark the dependency: %q", view)
	}
}

func TestSelectionScreenFiltersByPlane(t *testing.T) {
	const planeCatalog = `version: 1
project: detectai
planes: {floci: {}, aws: {}, dev: {}}
layers:
  - name: infra
    stacks:
      - {name: infra, slug: infra, driver: terraform}
    components:
      - {id: db, label: DB, stack: infra}
  - name: secrets
    planes: [floci, aws]
    stacks:
      - {name: api, slug: api, driver: terraform}
    components:
      - {id: api-secrets, label: Secrets, stack: api}
  - name: deployment
    planes: [dev]
    stacks:
      - {name: web, slug: web, driver: terraform}
    components:
      - {id: app, label: App, stack: web}
`
	for _, tc := range []struct {
		plane  int
		want   []string
		absent []string
	}{
		{0, []string{"DB", "Secrets"}, []string{"App"}},
		{2, []string{"DB", "App"}, []string{"Secrets"}},
	} {
		app := tui.New(loadCatalogContent(t, planeCatalog), &fakeRunner{}, &fakeCarrier{})
		for i := 0; i < tc.plane; i++ {
			app, _ = press(t, app, key(tea.KeyDown))
		}
		app, _ = press(t, app, key(tea.KeyEnter))
		view := app.View().Content
		for _, name := range tc.want {
			if !strings.Contains(view, name) {
				t.Errorf("plane %d: view does not show %q: %q", tc.plane, name, view)
			}
		}
		for _, name := range tc.absent {
			if strings.Contains(view, name) {
				t.Errorf("plane %d: view shows %q: %q", tc.plane, name, view)
			}
		}
	}
}

func TestStacksViewShowsCatalog(t *testing.T) {
	app := tui.New(loadCatalog(t), &fakeRunner{}, &fakeCarrier{})
	app, _ = press(t, app, key(tea.KeyEnter))
	view := app.View().Content
	for _, name := range []string{"first", "second"} {
		if !strings.Contains(view, name) {
			t.Errorf("view does not show %q: %q", name, view)
		}
	}
}

func TestRunShowsNotes(t *testing.T) {
	runner := &fakeRunner{results: []engine.Result{{
		Component: "first", Status: "applied",
		Notes: []string{"note: state ledger restored", "note: plan guard cleared — no live board would be duplicated"},
	}}}
	app := tui.New(loadCatalog(t), runner, &fakeCarrier{})
	app, _ = press(t, app, key(tea.KeyEnter))
	app, _ = press(t, app, key(tea.KeySpace))
	app = runCheck(t, app)
	app, cmd := press(t, app, key(tea.KeyEnter))
	app = drainCmd(t, app, cmd)

	view := app.View().Content
	for _, note := range []string{"note: state ledger restored", "plan guard cleared"} {
		if !strings.Contains(view, note) {
			t.Errorf("run view does not show note %q: %q", note, view)
		}
	}
}

func TestPlaneSwitchClearsSelection(t *testing.T) {
	app := tui.New(loadCatalog(t), &fakeRunner{}, &fakeCarrier{})
	app, _ = press(t, app, key(tea.KeyEnter))
	app, _ = press(t, app, key(tea.KeySpace))
	if len(app.Selection()) != 1 {
		t.Fatalf("selection = %v, want one component", app.Selection())
	}
	app, _ = press(t, app, key(tea.KeyEsc))
	if app.Screen() != "plane" {
		t.Fatalf("screen after esc = %q, want plane", app.Screen())
	}
	app, _ = press(t, app, key(tea.KeyDown))
	app, _ = press(t, app, key(tea.KeyEnter))

	if app.Plane() != "aws" {
		t.Errorf("plane = %q, want aws", app.Plane())
	}
	if len(app.Selection()) != 0 {
		t.Errorf("selection should be cleared on plane switch: %v", app.Selection())
	}
}

func TestApplyConfirmationGatesRun(t *testing.T) {
	runner := &fakeRunner{results: []engine.Result{{Component: "first", Status: "applied"}}}
	approval := &fakeApproval{needs: true}
	app := tui.New(loadCatalog(t), runner, &fakeCarrier{})
	app.SetApproval(approval)
	app, _ = press(t, app, key(tea.KeyEnter))
	app, _ = press(t, app, key(tea.KeySpace))
	app = runCheck(t, app)
	app, _ = press(t, app, key(tea.KeyDown))

	app, _ = press(t, app, key(tea.KeyEnter))
	if app.Screen() != "confirm" {
		t.Fatalf("screen after choosing apply = %q, want confirm", app.Screen())
	}
	if view := app.View().Content; !strings.Contains(view, "Apply changes on floci?") {
		t.Errorf("confirm view does not describe the apply: %q", view)
	}
	if len(runner.components) != 0 {
		t.Fatalf("runner should not run before confirmation: %v", runner.components)
	}

	app, cmd := press(t, app, textKey('y'))
	app = drainCmd(t, app, cmd)
	if app.Screen() != "run" {
		t.Fatalf("screen after confirming = %q, want run", app.Screen())
	}
	if !approval.confirmed || approval.confirmCalls != 1 {
		t.Errorf("approval confirmed = %v, calls = %d", approval.confirmed, approval.confirmCalls)
	}
	if runner.verb != "apply" {
		t.Errorf("runner verb = %q, want apply", runner.verb)
	}
}

func TestApplyConfirmationCancelReturnsToVerb(t *testing.T) {
	runner := &fakeRunner{}
	approval := &fakeApproval{needs: true}
	app := tui.New(loadCatalog(t), runner, &fakeCarrier{})
	app.SetApproval(approval)
	app, _ = press(t, app, key(tea.KeyEnter))
	app, _ = press(t, app, key(tea.KeySpace))
	app = runCheck(t, app)
	app, _ = press(t, app, key(tea.KeyDown))
	app, _ = press(t, app, key(tea.KeyEnter))
	if app.Screen() != "confirm" {
		t.Fatalf("screen after choosing apply = %q, want confirm", app.Screen())
	}

	app, cmd := press(t, app, textKey('n'))
	app, _ = drainConfirm(t, app, cmd)
	if app.Screen() != "verb" {
		t.Errorf("screen after cancelling = %q, want verb", app.Screen())
	}
	if approval.confirmed {
		t.Error("approval should not be confirmed after cancel")
	}
	if len(runner.components) != 0 {
		t.Errorf("runner should not run after cancel: %v", runner.components)
	}
}

func TestPreflightFailureBlocksVerbSelection(t *testing.T) {
	preflight := &fakePreflight{err: errors.New("NEW_RELIC_API_KEY must be a New Relic user API key (NRAK-...)")}
	app := tui.New(loadCatalog(t), &fakeRunner{}, &fakeCarrier{})
	app.SetPreflight(preflight)
	app, _ = press(t, app, key(tea.KeyEnter))
	app, _ = press(t, app, key(tea.KeySpace))
	app = runCheck(t, app)

	if app.Screen() != "check" {
		t.Errorf("screen = %q, want check (error surface)", app.Screen())
	}
	if view := app.View().Content; !strings.Contains(view, "NRAK-") {
		t.Errorf("check view does not show the preflight failure: %q", view)
	}
	if len(preflight.calls) != 1 {
		t.Errorf("preflight calls = %v", preflight.calls)
	}
}

func openStateScreen(t *testing.T, app *tui.Model) *tui.Model {
	t.Helper()
	app, cmd := press(t, app, key('s'))
	if cmd == nil {
		t.Fatal("pressing s on the verb screen should load state")
	}
	app = drainCmd(t, app, cmd)
	if app.Screen() != "state" {
		t.Fatalf("screen = %q, want state", app.Screen())
	}
	return app
}

func openStateMenu(t *testing.T, app *tui.Model) *tui.Model {
	t.Helper()
	app, _ = press(t, app, key('x'))
	if app.Screen() != "state" {
		t.Fatalf("screen after x = %q, want state", app.Screen())
	}
	if view := app.View().Content; !strings.Contains(view, "ACTIONS") || !strings.Contains(view, "Backup") || !strings.Contains(view, "esc close") {
		t.Fatalf("state menu should render after x: %q", view)
	}
	return app
}

func TestStateScreenShowsStatusAndBackup(t *testing.T) {
	state := &fakeState{
		view: []engine.StackState{{
			Stack: "first", Slug: "first", Bucket: "detectai-first-tfstate-000000000000", Key: "first/floci/terraform.tfstate",
			LedgerPresent: true,
			Snapshots:     []engine.SnapshotInfo{{Path: "/tmp/latest.tfstate", Serial: 7, SavedAt: "2026-12-06T12:00:00Z", Latest: true}},
		}},
		backupNotes: []string{"note: saved local state snapshot (serial 7)"},
	}
	app := tui.New(loadCatalog(t), &fakeRunner{}, &fakeCarrier{})
	app.SetState(state)
	app, _ = press(t, app, key(tea.KeyEnter))
	app, _ = press(t, app, key(tea.KeySpace))
	app = runCheck(t, app)
	app = openStateScreen(t, app)

	view := app.View().Content
	for _, want := range []string{"first", "present", "SERIAL", "2026-12-06 12:00 UTC", "latest.tfstate", "[latest]", "╭"} {
		if !strings.Contains(view, want) {
			t.Errorf("state view does not show %q: %q", want, view)
		}
	}
	if strings.Contains(view, "/tmp/latest.tfstate") {
		t.Errorf("state view should show snapshot basenames, not full paths: %q", view)
	}
	if strings.Contains(view, "detectai-first-tfstate-000000000000") {
		t.Errorf("state view should not repeat the bucket path: %q", view)
	}

	app = openStateMenu(t, app)
	app, _ = press(t, app, key('b'))
	if app.Screen() != "confirm" {
		t.Fatalf("screen after choosing backup = %q, want confirm", app.Screen())
	}
	if view := app.View().Content; !strings.Contains(view, "Backup state on floci?") {
		t.Errorf("backup confirm should describe the backup: %q", view)
	}
	if len(state.backupCalls) != 0 {
		t.Fatalf("backup should not run before confirmation: %v", state.backupCalls)
	}
	app, cmd := press(t, app, textKey('y'))
	app = drainCmd(t, app, cmd)
	if app.Screen() != "state" {
		t.Fatalf("screen after confirming backup = %q, want state", app.Screen())
	}
	if len(state.backupCalls) != 1 || state.backupCalls[0] != "first" {
		t.Fatalf("backup calls = %v", state.backupCalls)
	}
	if view := app.View().Content; !strings.Contains(view, "note: saved local state snapshot") {
		t.Errorf("state view does not show the backup note: %q", view)
	}
}

func TestStateRestoreConfirmFlow(t *testing.T) {
	state := &fakeState{
		view: []engine.StackState{{Stack: "first", Slug: "first", Snapshots: []engine.SnapshotInfo{
			{Path: "/tmp/first/floci/latest.tfstate", Serial: 7, SavedAt: "2026-12-06T12:00:00Z", Latest: true},
			{Path: "/tmp/first/floci/20261205-120000.tfstate", Serial: 6, SavedAt: "2026-12-05T12:00:00Z"},
		}}},
		restoreNotes: []string{"note: restored latest snapshot"},
	}
	app := tui.New(loadCatalog(t), &fakeRunner{}, &fakeCarrier{})
	app.SetState(state)
	app, _ = press(t, app, key(tea.KeyEnter))
	app, _ = press(t, app, key(tea.KeySpace))
	app = runCheck(t, app)
	app = openStateScreen(t, app)

	app = openStateMenu(t, app)
	app, _ = press(t, app, key('r'))
	if app.Screen() != "confirm" {
		t.Fatalf("screen after choosing restore = %q, want confirm", app.Screen())
	}
	if len(state.restoreCalls) != 0 {
		t.Fatalf("restore should not run before confirmation: %+v", state.restoreCalls)
	}

	app, cmd := press(t, app, textKey('n'))
	app, _ = drainConfirm(t, app, cmd)
	if app.Screen() != "state" {
		t.Fatalf("screen after cancelling restore = %q, want state", app.Screen())
	}
	if len(state.restoreCalls) != 0 {
		t.Fatalf("restore should not run after cancel: %+v", state.restoreCalls)
	}

	app = openStateMenu(t, app)
	app, _ = press(t, app, key('r'))
	app, cmd = press(t, app, textKey('y'))
	app = drainCmd(t, app, cmd)
	if app.Screen() != "state" {
		t.Fatalf("screen after confirming restore = %q, want state", app.Screen())
	}
	if len(state.restoreCalls) != 1 || state.restoreCalls[0].stack != "first" || !state.restoreCalls[0].force || state.restoreCalls[0].path != "/tmp/first/floci/latest.tfstate" {
		t.Fatalf("restore calls = %+v, want the cursor snapshot (latest)", state.restoreCalls)
	}
	if view := app.View().Content; !strings.Contains(view, "note: restored latest snapshot") {
		t.Errorf("state view does not show the restore note: %q", view)
	}
}

func TestStateSnapshotPickerRestoresCursorSnapshot(t *testing.T) {
	state := &fakeState{
		view: []engine.StackState{{Stack: "first", Slug: "first", Snapshots: []engine.SnapshotInfo{
			{Path: "/tmp/first/floci/latest.tfstate", Serial: 7, Latest: true},
			{Path: "/tmp/first/floci/20261205-120000.tfstate", Serial: 6},
		}}},
		restoreNotes: []string{"note: restored older snapshot"},
	}
	app := tui.New(loadCatalog(t), &fakeRunner{}, &fakeCarrier{})
	app.SetState(state)
	app, _ = press(t, app, key(tea.KeyEnter))
	app, _ = press(t, app, key(tea.KeySpace))
	app = runCheck(t, app)
	app = openStateScreen(t, app)

	app, _ = press(t, app, key(tea.KeyDown))
	app = openStateMenu(t, app)
	app, _ = press(t, app, key('r'))
	if app.Screen() != "confirm" {
		t.Fatalf("screen after choosing restore = %q, want confirm", app.Screen())
	}
	if view := app.View().Content; !strings.Contains(view, "20261205-120000.tfstate") {
		t.Errorf("confirm should name the cursor snapshot: %q", view)
	}
	app, cmd := press(t, app, textKey('y'))
	_ = drainCmd(t, app, cmd)
	if len(state.restoreCalls) != 1 || state.restoreCalls[0].path != "/tmp/first/floci/20261205-120000.tfstate" {
		t.Fatalf("restore calls = %+v, want the older snapshot", state.restoreCalls)
	}
}

func TestStateDropKeyDoesNothing(t *testing.T) {
	state := &fakeState{view: []engine.StackState{{Stack: "first", Slug: "first", SeederRole: "detectai-first-seeder", SessionCached: true}}}
	app := tui.New(loadCatalog(t), &fakeRunner{}, &fakeCarrier{})
	app.SetState(state)
	app, _ = press(t, app, key(tea.KeyEnter))
	app, _ = press(t, app, key(tea.KeySpace))
	app = runCheck(t, app)
	app = openStateScreen(t, app)

	if view := app.View().Content; strings.Contains(view, "d drop seeder") {
		t.Errorf("state footer should not offer drop seeder: %q", view)
	}
	app, cmd := press(t, app, key('d'))
	if cmd != nil {
		t.Errorf("pressing d on the state screen should not start a drop")
	}
	if app.Screen() != "state" {
		t.Fatalf("screen after d = %q, want state", app.Screen())
	}
	if len(state.dropCalls) != 0 {
		t.Fatalf("drop should not run from the state screen: %v", state.dropCalls)
	}
}

func TestStateImportRecoverFlow(t *testing.T) {
	state := &fakeState{
		view:         []engine.StackState{{Stack: "first", Slug: "first"}},
		recoverNotes: []string{"note: generated imports.tf with 39 imports", "note: recovered state by import"},
	}
	app := tui.New(loadCatalog(t), &fakeRunner{}, &fakeCarrier{})
	app.SetState(state)
	app, _ = press(t, app, key(tea.KeyEnter))
	app, _ = press(t, app, key(tea.KeySpace))
	app = runCheck(t, app)
	app = openStateScreen(t, app)

	app = openStateMenu(t, app)
	app, _ = press(t, app, key('i'))
	if app.Screen() != "confirm" {
		t.Fatalf("screen after choosing import recover = %q, want confirm", app.Screen())
	}
	if view := app.View().Content; !strings.Contains(view, "Recover state by importing live New Relic resources?") {
		t.Errorf("confirm view does not describe the recovery: %q", view)
	}
	if len(state.recoverCalls) != 0 {
		t.Fatalf("recovery should not run before confirmation: %v", state.recoverCalls)
	}

	app, cmd := press(t, app, textKey('n'))
	app, _ = drainConfirm(t, app, cmd)
	if app.Screen() != "state" {
		t.Fatalf("screen after cancelling recovery = %q, want state", app.Screen())
	}
	if len(state.recoverCalls) != 0 {
		t.Fatalf("recovery should not run after cancel: %v", state.recoverCalls)
	}

	app = openStateMenu(t, app)
	app, _ = press(t, app, key('i'))
	app, cmd = press(t, app, textKey('y'))
	app = drainCmd(t, app, cmd)
	if app.Screen() != "state" {
		t.Fatalf("screen after confirming recovery = %q, want state", app.Screen())
	}
	if len(state.recoverCalls) != 1 || state.recoverCalls[0] != "first" {
		t.Fatalf("recover calls = %v", state.recoverCalls)
	}
	if view := app.View().Content; !strings.Contains(view, "note: recovered state by import") {
		t.Errorf("state view does not show the recovery note: %q", view)
	}
}

func TestDestroyOptionsFlow(t *testing.T) {
	runner := &fakeRunner{results: []engine.Result{{Component: "first", Status: "destroyed"}}}
	app := tui.New(loadCatalog(t), runner, &fakeCarrier{})
	app, _ = press(t, app, key(tea.KeyEnter))
	app, _ = press(t, app, key(tea.KeySpace))
	app = runCheck(t, app)
	app, _ = press(t, app, key(tea.KeyDown))
	app, _ = press(t, app, key(tea.KeyDown))

	app, _ = press(t, app, key(tea.KeyEnter))
	if app.Screen() != "destroy-options" {
		t.Fatalf("screen after choosing destroy = %q, want destroy-options", app.Screen())
	}
	if view := app.View().Content; !strings.Contains(view, "Purge state bucket") {
		t.Errorf("destroy options view does not list purge: %q", view)
	}
	if len(runner.components) != 0 {
		t.Fatalf("runner should not run before options are submitted: %v", runner.components)
	}

	app, _ = press(t, app, tea.KeyPressMsg{Code: tea.KeySpace, Text: " "})
	app, cmd := press(t, app, key(tea.KeyEnter))
	app = drainCmd(t, app, cmd)
	if app.Screen() != "run" {
		t.Fatalf("screen after submitting options = %q, want run", app.Screen())
	}
	if runner.verb != "destroy" {
		t.Errorf("runner verb = %q, want destroy", runner.verb)
	}
	if !runner.runOpts.Destroy.PurgeState {
		t.Errorf("purge option = false, want the first option selected: %+v", runner.runOpts.Destroy)
	}
	if runner.runOpts.Destroy.DropSeeder {
		t.Errorf("drop seeder should stay off: %+v", runner.runOpts.Destroy)
	}
}

func TestDestroyOnDevSkipsOptions(t *testing.T) {
	runner := &fakeRunner{results: []engine.Result{{Component: "first", Status: "destroyed"}}}
	app := tui.New(loadCatalog(t), runner, &fakeCarrier{})
	app, _ = press(t, app, key(tea.KeyDown))
	app, _ = press(t, app, key(tea.KeyDown))
	app, _ = press(t, app, key(tea.KeyEnter))
	app, _ = press(t, app, key(tea.KeySpace))
	app = runCheck(t, app)
	app, _ = press(t, app, key(tea.KeyDown))
	app, _ = press(t, app, key(tea.KeyDown))

	app, cmd := press(t, app, key(tea.KeyEnter))
	if app.Screen() == "destroy-options" {
		t.Fatalf("destroy on the dev plane should not ask for destroy options")
	}
	app = drainCmd(t, app, cmd)
	if app.Screen() != "run" {
		t.Fatalf("screen after choosing destroy on dev = %q, want run", app.Screen())
	}
	if runner.plane != "dev" || runner.verb != "destroy" {
		t.Errorf("runner got plane=%q verb=%q, want dev/destroy", runner.plane, runner.verb)
	}
	if runner.runOpts.Destroy != (engine.DestroyOptions{}) {
		t.Errorf("destroy options = %+v, want none on the dev plane", runner.runOpts.Destroy)
	}
}

func TestDestroyOptionsEscapeReturnsToVerb(t *testing.T) {
	runner := &fakeRunner{}
	app := tui.New(loadCatalog(t), runner, &fakeCarrier{})
	app, _ = press(t, app, key(tea.KeyEnter))
	app, _ = press(t, app, key(tea.KeySpace))
	app = runCheck(t, app)
	app, _ = press(t, app, key(tea.KeyDown))
	app, _ = press(t, app, key(tea.KeyDown))
	app, _ = press(t, app, key(tea.KeyEnter))
	if app.Screen() != "destroy-options" {
		t.Fatalf("screen after choosing destroy = %q, want destroy-options", app.Screen())
	}

	app, _ = press(t, app, key(tea.KeyEsc))
	if app.Screen() != "verb" {
		t.Errorf("screen after esc = %q, want verb", app.Screen())
	}
	if len(runner.components) != 0 {
		t.Errorf("runner should not run after esc: %v", runner.components)
	}
}

func TestStateRefreshFlow(t *testing.T) {
	carrier := &fakeCarrier{
		serial:               "arn:aws:iam::123456789012:mfa/alice",
		needsTokenAfterClear: true,
		refreshNotes:         []string{"refreshed session for detectai-first-seeder"},
	}
	app := tui.New(loadCatalog(t), &fakeRunner{}, carrier)
	app.SetState(&fakeState{view: []engine.StackState{{Stack: "first", Slug: "first", LedgerPresent: true}}})
	app, _ = press(t, app, key(tea.KeyEnter))
	app, _ = press(t, app, key(tea.KeySpace))
	app = runCheck(t, app)
	app = openStateScreen(t, app)

	app = openStateMenu(t, app)
	app, _ = press(t, app, key('f'))
	if app.Screen() != "confirm" {
		t.Fatalf("screen after choosing refresh = %q, want confirm", app.Screen())
	}
	if view := app.View().Content; !strings.Contains(view, "Refresh session on floci?") {
		t.Errorf("refresh confirm should describe the refresh: %q", view)
	}
	if len(carrier.clears) != 0 {
		t.Fatalf("refresh must confirm before clearing cached sessions: %+v", carrier.clears)
	}
	app, cmd := press(t, app, textKey('y'))
	if cmd == nil {
		t.Fatal("confirming refresh should start the refresh check")
	}
	app = drainCmd(t, app, cmd)
	if app.Screen() != "mfa" {
		t.Fatalf("screen after refresh check = %q, want mfa (cache was cleared)", app.Screen())
	}
	if len(carrier.clears) != 1 {
		t.Fatalf("refresh should clear cached sessions first: %+v", carrier.clears)
	}
	for _, digit := range "123456" {
		app, _ = press(t, app, textKey(rune(digit)))
	}
	app, submit := press(t, app, key(tea.KeyEnter))
	app = drainCmd(t, app, submit)
	if app.Screen() != "state" {
		t.Fatalf("screen after refresh = %q, want state", app.Screen())
	}
	if len(carrier.refreshes) != 1 || carrier.refreshes[0].token != "123456" {
		t.Fatalf("refreshes = %+v", carrier.refreshes)
	}
	if view := app.View().Content; !strings.Contains(view, "refreshed session for detectai-first-seeder") {
		t.Errorf("state view does not show the refresh note: %q", view)
	}
}

func TestStateScreenMergesLatestDuplicate(t *testing.T) {
	state := &fakeState{
		view: []engine.StackState{{Stack: "first", Slug: "first", LedgerPresent: true, Snapshots: []engine.SnapshotInfo{
			{Path: "/tmp/first/floci/latest.tfstate", Serial: 5, SavedAt: "2026-12-09T07:07:01Z", Latest: true},
			{Path: "/tmp/first/floci/20261209-070701.tfstate", Serial: 5, SavedAt: "2026-12-09T07:07:01Z"},
			{Path: "/tmp/first/floci/20261208-155155.tfstate", Serial: 3, SavedAt: "2026-12-08T15:51:55Z"},
		}}},
	}
	app := tui.New(loadCatalog(t), &fakeRunner{}, &fakeCarrier{})
	app.SetState(state)
	app, _ = press(t, app, key(tea.KeyEnter))
	app, _ = press(t, app, key(tea.KeySpace))
	app = runCheck(t, app)
	app = openStateScreen(t, app)

	view := app.View().Content
	if got := strings.Count(view, "latest.tfstate"); got != 1 {
		t.Errorf("latest.tfstate appears %d times, want the merged row only: %q", got, view)
	}
	if strings.Contains(view, "20261209-070701.tfstate") {
		t.Errorf("duplicate timestamped twin should be hidden: %q", view)
	}

	app, _ = press(t, app, key(tea.KeyDown))
	app = openStateMenu(t, app)
	app, _ = press(t, app, key('r'))
	if app.Screen() != "confirm" {
		t.Fatalf("screen after choosing restore = %q, want confirm", app.Screen())
	}
	if view := app.View().Content; !strings.Contains(view, "20261208-155155.tfstate") {
		t.Errorf("confirm should name the older snapshot after one Down: %q", view)
	}
}

func TestStateCursorCrossesStacks(t *testing.T) {
	state := &fakeState{
		view: []engine.StackState{
			{Stack: "first", Slug: "first", LedgerPresent: true, Snapshots: []engine.SnapshotInfo{
				{Path: "/tmp/first/floci/latest.tfstate", Serial: 7, SavedAt: "2026-12-06T12:00:00Z", Latest: true},
			}},
			{Stack: "second", Slug: "second", LedgerPresent: true, Snapshots: []engine.SnapshotInfo{
				{Path: "/tmp/second/floci/latest.tfstate", Serial: 2, SavedAt: "2026-12-06T11:00:00Z", Latest: true},
				{Path: "/tmp/second/floci/20261205-090000.tfstate", Serial: 1, SavedAt: "2026-12-05T09:00:00Z"},
			}},
			{Stack: "third", Slug: "third", LedgerPresent: false},
		},
	}
	app := tui.New(loadCatalog(t), &fakeRunner{}, &fakeCarrier{})
	app.SetState(state)
	app, _ = press(t, app, key(tea.KeyEnter))
	app, _ = press(t, app, key(tea.KeySpace))
	app = runCheck(t, app)
	app = openStateScreen(t, app)

	view := app.View().Content
	if got := strings.Count(view, "╭"); got != 2 {
		t.Errorf("table borders = %d, want one table per stack with snapshots: %q", got, view)
	}
	plain := stripANSI(view)
	for _, want := range []string{"third", "ledger empty · snapshots none"} {
		if !strings.Contains(plain, want) {
			t.Errorf("state view does not show %q: %q", want, plain)
		}
	}

	app, _ = press(t, app, key(tea.KeyDown))
	app, _ = press(t, app, key(tea.KeyDown))
	app = openStateMenu(t, app)
	app, _ = press(t, app, key('r'))
	if app.Screen() != "confirm" {
		t.Fatalf("screen after choosing restore = %q, want confirm", app.Screen())
	}
	if view := app.View().Content; !strings.Contains(view, "20261205-090000.tfstate") {
		t.Errorf("confirm should name the second stack's older snapshot after two Downs: %q", view)
	}
}

func TestStateScreenShowsPerStackError(t *testing.T) {
	state := &fakeState{
		view: []engine.StackState{
			{Stack: "first", Slug: "first", LedgerPresent: true, Snapshots: []engine.SnapshotInfo{
				{Path: "/tmp/first/floci/latest.tfstate", Serial: 7, SavedAt: "2026-12-06T12:00:00Z", Latest: true},
			}},
			{Stack: "second", Slug: "second", Err: "error: CHATS_API_KEY: missing or shorter than 16 chars\nerror: API_KEY: missing or shorter than 16 chars"},
		},
	}
	app := tui.New(loadCatalog(t), &fakeRunner{}, &fakeCarrier{})
	app.SetState(state)
	app, _ = press(t, app, key(tea.KeyEnter))
	app, _ = press(t, app, key(tea.KeySpace))
	app = runCheck(t, app)
	app = openStateScreen(t, app)

	view := app.View().Content
	for _, want := range []string{"╭", "latest.tfstate", "second", "✗ CHATS_API_KEY: missing or shorter than 16 chars", "✗ API_KEY: missing or shorter than 16 chars"} {
		if !strings.Contains(view, want) {
			t.Errorf("state view should show %q: %q", want, view)
		}
	}
	if strings.Contains(view, "error: CHATS_API_KEY") {
		t.Errorf("error prefixes should be stripped in the per-stack list: %q", view)
	}
}

func TestStateVerifyFlow(t *testing.T) {
	state := &fakeState{
		view: []engine.StackState{{Stack: "first", Slug: "first", LedgerPresent: true}},
		verifyRows: []secretsverify.Row{
			{Kind: "secret", Key: "API_KEY", Name: "API_KEY", Status: "matched"},
			{Kind: "ssm", Key: "PORT", Name: "/detectai/first/PORT", Prefix: "/detectai/first/", Status: "mismatch"},
		},
	}
	app := tui.New(loadCatalog(t), &fakeRunner{}, &fakeCarrier{})
	app.SetState(state)
	app, _ = press(t, app, key(tea.KeyEnter))
	app, _ = press(t, app, key(tea.KeySpace))
	app = runCheck(t, app)
	app = openStateScreen(t, app)

	app = openStateMenu(t, app)
	app, cmd := press(t, app, key('v'))
	if cmd == nil {
		t.Fatal("choosing verify should run verification without a confirmation")
	}
	app = drainCmd(t, app, cmd)
	if app.Screen() != "state" {
		t.Fatalf("screen after verify = %q, want state", app.Screen())
	}
	if len(state.verifyCalls) != 1 || state.verifyCalls[0] != "first" {
		t.Fatalf("verify calls = %v", state.verifyCalls)
	}
	view := app.View().Content
	for _, want := range []string{"SECRETS", "SSM", "API_KEY", "matched", "/detectai/first/PORT", "mismatch", "╭"} {
		if !strings.Contains(view, want) {
			t.Errorf("state view should render the verify table containing %q: %q", want, view)
		}
	}
	if strings.Index(view, "SECRETS") > strings.Index(view, "SSM") {
		t.Errorf("secrets table should render before the SSM table: %q", view)
	}
}

func TestApplyRunShowsVerifyTable(t *testing.T) {
	runner := &fakeRunner{results: []engine.Result{{
		Component: "first", Status: "applied", Detail: "verified — 2 keys matched",
		Verification: []secretsverify.Row{
			{Kind: "secret", Key: "API_KEY", Name: "API_KEY", Status: "matched"},
			{Kind: "ssm", Key: "PORT", Name: "/detectai/first/PORT", Prefix: "/detectai/first/", Status: "matched"},
		},
	}}}
	app := tui.New(loadCatalog(t), runner, &fakeCarrier{})
	app, _ = press(t, app, key(tea.KeyEnter))
	app, _ = press(t, app, key(tea.KeySpace))
	app = runCheck(t, app)
	app, _ = press(t, app, key(tea.KeyDown))

	_, cmd := press(t, app, key(tea.KeyEnter))
	app = drainCmd(t, app, cmd)
	view := app.View().Content
	for _, want := range []string{"SECRETS", "SSM", "API_KEY", "/detectai/first/PORT", "verified — 2 keys matched", "╭"} {
		if !strings.Contains(view, want) {
			t.Errorf("apply run view should render the verify table containing %q: %q", want, view)
		}
	}
	if strings.Index(view, "SECRETS") > strings.Index(view, "SSM") {
		t.Errorf("secrets table should render before the SSM table: %q", view)
	}
}

func TestCheckScreenBusySpinner(t *testing.T) {
	app := tui.New(loadCatalog(t), &fakeRunner{}, &fakeCarrier{})
	app, _ = press(t, app, key(tea.KeyEnter))
	app, _ = press(t, app, key(tea.KeySpace))

	app, cmd := press(t, app, key(tea.KeyEnter))
	if app.Screen() != "check" {
		t.Fatalf("screen = %q, want check", app.Screen())
	}
	before := app.View().Content
	if !strings.Contains(before, "checking sessions…") {
		t.Fatalf("check view should show the busy label: %q", before)
	}
	app, tickCmd := press(t, app, spinner.TickMsg{})
	if tickCmd == nil {
		t.Fatal("tick loop should continue while checking")
	}
	if after := app.View().Content; after == before {
		t.Errorf("spinner frame should advance on tick:\nbefore %q\nafter  %q", before, after)
	}

	app = drainCmd(t, app, cmd)
	if app.Screen() != "verb" {
		t.Fatalf("screen after check = %q, want verb", app.Screen())
	}
	if view := app.View().Content; strings.Contains(view, "checking sessions…") {
		t.Errorf("busy label should clear after the check: %q", view)
	}
	_, tickCmd = press(t, app, spinner.TickMsg{})
	if tickCmd != nil {
		t.Error("tick loop should stop once the check finishes")
	}
}

func TestStateScreenBusyWhileLoadingAndBackup(t *testing.T) {
	state := &fakeState{
		view: []engine.StackState{{Stack: "first", Slug: "first", LedgerPresent: true, Snapshots: []engine.SnapshotInfo{
			{Path: "/tmp/first/floci/latest.tfstate", Serial: 7, SavedAt: "2026-12-06T12:00:00Z", Latest: true},
		}}},
		backupNotes: []string{"note: saved local state snapshot (serial 7)"},
	}
	app := tui.New(loadCatalog(t), &fakeRunner{}, &fakeCarrier{})
	app.SetState(state)
	app, _ = press(t, app, key(tea.KeyEnter))
	app, _ = press(t, app, key(tea.KeySpace))
	app = runCheck(t, app)

	app, cmd := press(t, app, key('s'))
	if cmd == nil {
		t.Fatal("pressing s should load state")
	}
	if view := app.View().Content; !strings.Contains(view, "loading state…") {
		t.Fatalf("state view should show the loading label: %q", view)
	}
	app = drainCmd(t, app, cmd)
	if view := app.View().Content; strings.Contains(view, "loading state…") || !strings.Contains(view, "╭") {
		t.Fatalf("state view should clear the label and render the table: %q", view)
	}

	app = openStateMenu(t, app)
	app, _ = press(t, app, key('b'))
	if app.Screen() != "confirm" {
		t.Fatalf("screen after choosing backup = %q, want confirm", app.Screen())
	}
	app, cmd = press(t, app, textKey('y'))
	app, cmd = advanceConfirm(t, app, cmd)
	if cmd == nil {
		t.Fatal("confirming backup should run a backup")
	}
	if app.Screen() != "state" {
		t.Fatalf("screen after advancing backup confirm = %q, want state", app.Screen())
	}
	if view := app.View().Content; !strings.Contains(view, "backing up…") || !strings.Contains(view, "╭") {
		t.Fatalf("busy view should keep the table and show the backup label: %q", view)
	}
	if _, dup := press(t, app, key('x')); dup != nil {
		t.Error("the menu trigger should be ignored while busy")
	}
	if _, dup := press(t, app, key('b')); dup != nil {
		t.Error("action keys should be ignored while busy")
	}
	if len(state.backupCalls) != 0 {
		t.Fatalf("backup should not have run yet: %v", state.backupCalls)
	}

	app = drainCmd(t, app, cmd)
	if len(state.backupCalls) != 1 {
		t.Fatalf("backup calls = %v, want 1 after draining", state.backupCalls)
	}
	if view := app.View().Content; strings.Contains(view, "backing up…") || !strings.Contains(view, "note: saved local state snapshot") {
		t.Errorf("busy label should clear and the note should show: %q", view)
	}
}

func TestStateBusyClearsOnError(t *testing.T) {
	state := &fakeState{statusErr: errors.New("emulator unreachable")}
	app := tui.New(loadCatalog(t), &fakeRunner{}, &fakeCarrier{})
	app.SetState(state)
	app, _ = press(t, app, key(tea.KeyEnter))
	app, _ = press(t, app, key(tea.KeySpace))
	app = runCheck(t, app)

	app, cmd := press(t, app, key('s'))
	if view := app.View().Content; !strings.Contains(view, "loading state…") {
		t.Fatalf("state view should show the loading label: %q", view)
	}
	app = drainCmd(t, app, cmd)
	view := app.View().Content
	if strings.Contains(view, "loading state…") {
		t.Errorf("busy label should clear on error: %q", view)
	}
	if !strings.Contains(view, "emulator unreachable") {
		t.Errorf("state view should show the error: %q", view)
	}
}

func TestStateClearSession(t *testing.T) {
	carrier := &fakeCarrier{clearNotes: []string{"cleared cached session for detectai-first-seeder"}}
	app := tui.New(loadCatalog(t), &fakeRunner{}, carrier)
	app.SetState(&fakeState{view: []engine.StackState{{Stack: "first", Slug: "first"}}})
	app, _ = press(t, app, key(tea.KeyEnter))
	app, _ = press(t, app, key(tea.KeySpace))
	app = runCheck(t, app)
	app = openStateScreen(t, app)

	app = openStateMenu(t, app)
	app, _ = press(t, app, key('c'))
	if app.Screen() != "confirm" {
		t.Fatalf("screen after choosing clear session = %q, want confirm", app.Screen())
	}
	if view := app.View().Content; !strings.Contains(view, "Clear cached sessions on floci?") {
		t.Errorf("clear confirm should describe the clear: %q", view)
	}
	if len(carrier.clears) != 0 {
		t.Fatalf("clear should not run before confirmation: %+v", carrier.clears)
	}
	app, cmd := press(t, app, textKey('y'))
	if cmd == nil {
		t.Fatal("confirming clear should clear sessions")
	}
	app = drainCmd(t, app, cmd)
	if len(carrier.clears) != 1 || carrier.clears[0].plane != "floci" {
		t.Fatalf("clears = %+v", carrier.clears)
	}
	if view := app.View().Content; !strings.Contains(view, "cleared cached session") {
		t.Errorf("state view does not show the clear note: %q", view)
	}
}

func TestStateMenuToggleAndNavigationKeepSnapshotCursor(t *testing.T) {
	state := &fakeState{
		view: []engine.StackState{{Stack: "first", Slug: "first", LedgerPresent: true, Snapshots: []engine.SnapshotInfo{
			{Path: "/tmp/first/floci/latest.tfstate", Serial: 7, Latest: true},
			{Path: "/tmp/first/floci/20261205-120000.tfstate", Serial: 6},
		}}},
	}
	app := tui.New(loadCatalog(t), &fakeRunner{}, &fakeCarrier{})
	app.SetState(state)
	app, _ = press(t, app, key(tea.KeyEnter))
	app, _ = press(t, app, key(tea.KeySpace))
	app = runCheck(t, app)
	app = openStateScreen(t, app)

	app, _ = press(t, app, key('x'))
	if view := app.View().Content; !strings.Contains(view, "latest.tfstate") || !strings.Contains(view, "serial 7") {
		t.Fatalf("menu restore item should name the cursor snapshot: %q", view)
	}
	app, _ = press(t, app, key(tea.KeyDown))
	app, _ = press(t, app, key(tea.KeyEsc))
	if view := app.View().Content; strings.Contains(view, "ACTIONS") {
		t.Errorf("esc should close the state menu: %q", view)
	}
	if app.Screen() != "state" {
		t.Fatalf("screen after closing menu = %q, want state", app.Screen())
	}

	app, _ = press(t, app, key('x'))
	app, cmd := press(t, app, key('q'))
	if cmd != nil {
		t.Error("q while the menu is open should close it, not quit")
	}
	if app.Screen() != "state" {
		t.Fatalf("screen after q in menu = %q, want state", app.Screen())
	}
	if view := app.View().Content; strings.Contains(view, "ACTIONS") {
		t.Errorf("q should close the state menu: %q", view)
	}

	app, _ = press(t, app, key('x'))
	app, _ = press(t, app, key(tea.KeyDown))
	app, _ = press(t, app, key(tea.KeyDown))
	app, _ = press(t, app, key('x'))
	if view := app.View().Content; strings.Contains(view, "ACTIONS") {
		t.Errorf("x should toggle the state menu closed: %q", view)
	}

	app = openStateMenu(t, app)
	app, _ = press(t, app, key('r'))
	if app.Screen() != "confirm" {
		t.Fatalf("screen after choosing restore = %q, want confirm", app.Screen())
	}
	if view := app.View().Content; !strings.Contains(view, "latest.tfstate") || strings.Contains(view, "20261205-120000.tfstate") {
		t.Errorf("menu navigation must not move the snapshot cursor: %q", view)
	}
	app, cmd = press(t, app, textKey('n'))
	app, _ = drainConfirm(t, app, cmd)
	if app.Screen() != "state" {
		t.Fatalf("screen after cancelling restore = %q, want state", app.Screen())
	}
	if len(state.restoreCalls) != 0 {
		t.Fatalf("restore should not run after cancel: %+v", state.restoreCalls)
	}
}

func TestStateBareActionLettersDoNothingOutsideMenu(t *testing.T) {
	state := &fakeState{
		view:         []engine.StackState{{Stack: "first", Slug: "first", LedgerPresent: true, Snapshots: []engine.SnapshotInfo{{Path: "/tmp/latest.tfstate", Serial: 7, Latest: true}}}},
		backupNotes:  []string{"note: backup"},
		restoreNotes: []string{"note: restore"},
		recoverNotes: []string{"note: recover"},
		verifyRows:   []secretsverify.Row{{Kind: "secret", Key: "API_KEY", Name: "API_KEY", Status: "matched"}},
	}
	carrier := &fakeCarrier{serial: "arn:aws:iam::123456789012:mfa/alice", needsTokenAfterClear: true}
	app := tui.New(loadCatalog(t), &fakeRunner{}, carrier)
	app.SetState(state)
	app, _ = press(t, app, key(tea.KeyEnter))
	app, _ = press(t, app, key(tea.KeySpace))
	app = runCheck(t, app)
	app = openStateScreen(t, app)

	for _, code := range []rune{'b', 'r', 'i', 'v', 'c', 'f'} {
		var cmd tea.Cmd
		app, cmd = press(t, app, key(code))
		if cmd != nil {
			t.Errorf("pressing %q on the state screen should not start an action", code)
		}
		if app.Screen() != "state" {
			t.Fatalf("screen after %q = %q, want state", code, app.Screen())
		}
	}
	if len(state.backupCalls) != 0 || len(state.restoreCalls) != 0 || len(state.recoverCalls) != 0 || len(state.verifyCalls) != 0 {
		t.Fatalf("bare letters ran state actions: backup=%v restore=%+v recover=%v verify=%v", state.backupCalls, state.restoreCalls, state.recoverCalls, state.verifyCalls)
	}
	if len(carrier.clears) != 0 || len(carrier.refreshes) != 0 || len(carrier.checks) != 1 {
		t.Fatalf("bare letters ran session actions: clears=%+v refreshes=%+v checks=%+v", carrier.clears, carrier.refreshes, carrier.checks)
	}
	if view := app.View().Content; !strings.Contains(view, "x actions") || strings.Contains(view, "b backup") {
		t.Errorf("state footer should offer the menu instead of bare letters: %q", view)
	}
}

func TestStateMenuRestoreDisabledWithoutSnapshots(t *testing.T) {
	state := &fakeState{view: []engine.StackState{{Stack: "first", Slug: "first", LedgerPresent: false}}}
	app := tui.New(loadCatalog(t), &fakeRunner{}, &fakeCarrier{})
	app.SetState(state)
	app, _ = press(t, app, key(tea.KeyEnter))
	app, _ = press(t, app, key(tea.KeySpace))
	app = runCheck(t, app)
	app = openStateScreen(t, app)

	app = openStateMenu(t, app)
	if view := app.View().Content; !strings.Contains(view, "no snapshots") {
		t.Fatalf("disabled restore should say why: %q", view)
	}
	app, cmd := press(t, app, key('r'))
	if cmd != nil || app.Screen() != "state" {
		t.Fatalf("choosing disabled restore should do nothing: screen=%q cmd=%v", app.Screen(), cmd)
	}
	if view := app.View().Content; !strings.Contains(view, "ACTIONS") {
		t.Errorf("menu should stay open after a disabled choice: %q", view)
	}

	app, _ = press(t, app, key(tea.KeyDown))
	app, _ = press(t, app, key(tea.KeyEnter))
	if app.Screen() != "confirm" {
		t.Fatalf("screen after Down+Enter past disabled restore = %q, want confirm (import recover)", app.Screen())
	}
	if view := app.View().Content; !strings.Contains(view, "Recover state by importing live New Relic resources?") {
		t.Errorf("Down from Backup should skip disabled Restore to Import: %q", view)
	}
	app, cmd = press(t, app, textKey('n'))
	app, _ = drainConfirm(t, app, cmd)
	if len(state.restoreCalls) != 0 || len(state.recoverCalls) != 0 {
		t.Fatalf("cancelled import should not run: restore=%+v recover=%v", state.restoreCalls, state.recoverCalls)
	}
}

func TestStateMenuConfirmCancelsAreNoOps(t *testing.T) {
	setup := func(t *testing.T) (*tui.Model, *fakeState, *fakeCarrier) {
		t.Helper()
		state := &fakeState{view: []engine.StackState{{Stack: "first", Slug: "first", LedgerPresent: true}}}
		carrier := &fakeCarrier{serial: "arn:aws:iam::123456789012:mfa/alice"}
		app := tui.New(loadCatalog(t), &fakeRunner{}, carrier)
		app.SetState(state)
		app, _ = press(t, app, key(tea.KeyEnter))
		app, _ = press(t, app, key(tea.KeySpace))
		app = runCheck(t, app)
		return openStateScreen(t, app), state, carrier
	}
	cancel := func(t *testing.T, app *tui.Model) *tui.Model {
		t.Helper()
		app, cmd := press(t, app, textKey('n'))
		app, _ = drainConfirm(t, app, cmd)
		if app.Screen() != "state" {
			t.Fatalf("screen after cancel = %q, want state", app.Screen())
		}
		if view := app.View().Content; strings.Contains(view, "ACTIONS") {
			t.Errorf("menu should stay closed after a cancelled confirm: %q", view)
		}
		return app
	}

	t.Run("backup via Enter", func(t *testing.T) {
		app, state, _ := setup(t)
		app = openStateMenu(t, app)
		app, _ = press(t, app, key(tea.KeyEnter))
		if app.Screen() != "confirm" {
			t.Fatalf("screen after Enter on Backup = %q, want confirm", app.Screen())
		}
		app = cancel(t, app)
		if len(state.backupCalls) != 0 {
			t.Fatalf("cancelled backup should not run: %v", state.backupCalls)
		}
	})

	t.Run("clear session", func(t *testing.T) {
		app, _, carrier := setup(t)
		app = openStateMenu(t, app)
		app, _ = press(t, app, key('c'))
		if app.Screen() != "confirm" {
			t.Fatalf("screen after choosing clear = %q, want confirm", app.Screen())
		}
		app = cancel(t, app)
		if len(carrier.clears) != 0 {
			t.Fatalf("cancelled clear should not run: %+v", carrier.clears)
		}
	})

	t.Run("refresh session", func(t *testing.T) {
		app, _, carrier := setup(t)
		app = openStateMenu(t, app)
		app, _ = press(t, app, key('f'))
		if app.Screen() != "confirm" {
			t.Fatalf("screen after choosing refresh = %q, want confirm", app.Screen())
		}
		app = cancel(t, app)
		if len(carrier.clears) != 0 || len(carrier.refreshes) != 0 || len(carrier.checks) != 1 {
			t.Fatalf("cancelled refresh should not clear, check, or refresh: clears=%+v refreshes=%+v checks=%v", carrier.clears, carrier.refreshes, carrier.checks)
		}
	})
}

func TestStateMenuCenteredOverlayOnSizedTerminal(t *testing.T) {
	state := &fakeState{view: []engine.StackState{{Stack: "first", Slug: "first", LedgerPresent: true, Snapshots: []engine.SnapshotInfo{
		{Path: "/tmp/first/floci/latest.tfstate", Serial: 7, SavedAt: "2026-12-06T12:00:00Z", Latest: true},
	}}}}
	app := tui.New(loadCatalog(t), &fakeRunner{}, &fakeCarrier{})
	app.SetState(state)
	app, _ = press(t, app, key(tea.KeyEnter))
	app, _ = press(t, app, key(tea.KeySpace))
	app = runCheck(t, app)
	app = openStateScreen(t, app)
	app = resizeWindow(t, app, 80, 24)

	app, _ = press(t, app, key('x'))
	view := frameView(t, app, 24)
	for _, want := range []string{"ACTIONS", "Backup", "Restore", "State on floci", "esc close"} {
		if !strings.Contains(view, want) {
			t.Errorf("sized state view with menu should show %q: %q", want, view)
		}
	}
	lines := strings.Split(view, "\n")
	for i, line := range lines {
		if !strings.Contains(line, "ACTIONS") {
			continue
		}
		if i <= 2 {
			t.Errorf("menu should float centered over the state view, found at line %d: %q", i, view)
		}
	}
	for _, line := range lines {
		if !strings.Contains(line, "Backup") {
			continue
		}
		if inset := strings.Index(stripANSI(line), "Backup"); inset < 10 {
			t.Errorf("menu should float centered over the state view, Backup inset = %d: %q", inset, view)
		}
	}

	app, _ = press(t, app, key(tea.KeyPgDown))
	view = frameView(t, app, 24)
	if !strings.Contains(view, "ACTIONS") {
		t.Errorf("pgdn should not scroll while the menu is open: %q", view)
	}
}

func TestPreflightNotesShownOnVerbScreen(t *testing.T) {
	preflight := &fakePreflight{notes: []string{"newrelic: account 123456 (detectai-eu)"}}
	app := tui.New(loadCatalog(t), &fakeRunner{}, &fakeCarrier{})
	app.SetPreflight(preflight)
	app, _ = press(t, app, key(tea.KeyEnter))
	app, _ = press(t, app, key(tea.KeySpace))
	app = runCheck(t, app)

	if app.Screen() != "verb" {
		t.Fatalf("screen = %q, want verb", app.Screen())
	}
	if view := app.View().Content; !strings.Contains(view, "newrelic: account 123456 (detectai-eu)") {
		t.Errorf("verb view does not show the preflight note: %q", view)
	}
}

func resizeWindow(t *testing.T, app *tui.Model, width, height int) *tui.Model {
	t.Helper()
	app, _ = press(t, app, tea.WindowSizeMsg{Width: width, Height: height})
	return app
}

func frameView(t *testing.T, app *tui.Model, maxLines int) string {
	t.Helper()
	view := app.View().Content
	if lines := strings.Split(view, "\n"); len(lines) > maxLines {
		t.Fatalf("frame has %d lines, want at most %d:\n%s", len(lines), maxLines, view)
	}
	return view
}

func numberedNotes(prefix string, n int) []string {
	notes := make([]string, 0, n)
	for i := 1; i <= n; i++ {
		notes = append(notes, fmt.Sprintf("%s-%02d", prefix, i))
	}
	return notes
}

func manyComponentsCatalog(t *testing.T, n int) string {
	t.Helper()
	var b strings.Builder
	b.WriteString(`version: 1
project: detectai
planes: {floci: {}, aws: {}, dev: {}}
layers:
  - name: infra
    stacks:
      - {name: first, slug: first, driver: terraform}
    components:
`)
	for i := 1; i <= n; i++ {
		fmt.Fprintf(&b, "      - {id: c%02d, label: Item%02d, stack: first}\n", i, i)
	}
	return b.String()
}

func TestStacksWindowFollowsCursorAndWraps(t *testing.T) {
	app := tui.New(loadCatalogContent(t, manyComponentsCatalog(t, 20)), &fakeRunner{}, &fakeCarrier{})
	app = resizeWindow(t, app, 80, 10)
	app, _ = press(t, app, key(tea.KeyEnter))

	view := frameView(t, app, 10)
	if !strings.Contains(view, "Item01") || strings.Contains(view, "Item20") {
		t.Errorf("initial stacks view should show the first items only: %q", view)
	}
	if lines := strings.Split(view, "\n"); !strings.Contains(lines[len(lines)-1], "pgup/pgdn scroll") {
		t.Errorf("footer should stay pinned at the bottom: %q", view)
	}

	for i := 0; i < 10; i++ {
		app, _ = press(t, app, key(tea.KeyDown))
		frameView(t, app, 10)
	}
	if view := app.View().Content; !strings.Contains(view, "Item11") {
		t.Errorf("view should follow the cursor to Item11: %q", view)
	}

	for i := 0; i < 10; i++ {
		app, _ = press(t, app, key(tea.KeyDown))
		frameView(t, app, 10)
	}
	if view := app.View().Content; !strings.Contains(view, "Item01") {
		t.Errorf("view should wrap back to Item01: %q", view)
	}

	app, _ = press(t, app, tea.MouseWheelMsg{Button: tea.MouseWheelDown})
	app, _ = press(t, app, tea.MouseWheelMsg{Button: tea.MouseWheelDown})
	if view := frameView(t, app, 10); !strings.Contains(view, "Item10") {
		t.Errorf("mouse wheel should scroll the window away from the cursor: %q", view)
	}
	if selected := app.Selection(); len(selected) != 0 {
		t.Errorf("mouse wheel should not change the selection: %v", selected)
	}
	app, _ = press(t, app, key(tea.KeyDown))
	if view := app.View().Content; !strings.Contains(view, "Item02") {
		t.Errorf("moving the cursor should bring the cursor row back into view: %q", view)
	}
}

func TestRunWindowFollowsTailUntilScrolledUp(t *testing.T) {
	events := make(chan engine.Event, 8)
	app := tui.New(loadCatalog(t), &fakeRunner{}, &fakeCarrier{})
	app.SetProgress(events)
	app = resizeWindow(t, app, 80, 10)
	app, _ = press(t, app, key(tea.KeyEnter))
	app, _ = press(t, app, key(tea.KeySpace))
	app, _ = press(t, app, key(tea.KeyDown))
	app, _ = press(t, app, key(tea.KeySpace))
	app = runCheck(t, app)
	app, _ = press(t, app, key(tea.KeyEnter))
	if app.Screen() != "run" {
		t.Fatalf("screen = %q, want run", app.Screen())
	}

	_ = app.View()
	app, _ = press(t, app, engine.Event{Type: "start", Components: []string{"first", "second"}})
	_ = app.View()
	app, _ = press(t, app, engine.Event{Type: "phase", Component: "first", Line: "working…"})
	app, _ = press(t, app, engine.Event{Type: "phase", Component: "first", Line: "ledger checked"})
	app, _ = press(t, app, engine.Event{Type: "done", Result: engine.Result{
		Component: "first", Status: "applied", Notes: numberedNotes("first-note", 12),
	}})
	if view := frameView(t, app, 10); !strings.Contains(view, "ledger checked") || !strings.Contains(view, "1/2") {
		t.Errorf("live run view should stay pinned to the tail: %q", view)
	}

	// Notes are capped for display (4 shown + overflow count), so the
	// hidden notes surface as the "+N more notes" tail line.
	app, _ = press(t, app, key(tea.KeyPgUp))
	if view := frameView(t, app, 10); !strings.Contains(view, "+8 more notes") {
		t.Errorf("page up should reveal the capped notes summary: %q", view)
	}

	app, _ = press(t, app, engine.Event{Type: "done", Result: engine.Result{
		Component: "second", Status: "applied", Notes: numberedNotes("second-note", 12),
	}})
	if view := app.View().Content; !strings.Contains(view, "first-note-01") {
		t.Errorf("new output should not yank the view back to the tail: %q", view)
	}

	for i := 0; i < 4; i++ {
		app, _ = press(t, app, key(tea.KeyPgDown))
	}
	if view := frameView(t, app, 10); !strings.Contains(view, "second-note-04") || !strings.Contains(view, "2/2") {
		t.Errorf("page down should return to the tail: %q", view)
	}

	app, _ = press(t, app, engine.Event{Type: "complete", Results: []engine.Result{
		{Component: "first", Status: "applied"}, {Component: "second", Status: "applied"},
	}})
	if view := frameView(t, app, 10); !strings.Contains(view, "plan completed successfully") {
		t.Errorf("finished view should show the completion line at the tail: %q", view)
	}
}

func TestStateWindowFollowsSnapshotCursor(t *testing.T) {
	var stacks []engine.StackState
	for _, name := range []string{"first", "second", "third"} {
		v := engine.StackState{Stack: name, Slug: name, LedgerPresent: true}
		for i := 0; i < 4; i++ {
			v.Snapshots = append(v.Snapshots, engine.SnapshotInfo{
				Path: fmt.Sprintf("/tmp/%s/%s-snap%d.tfstate", name, name, i), Serial: i + 1,
			})
		}
		stacks = append(stacks, v)
	}
	state := &fakeState{view: stacks}
	app := tui.New(loadCatalog(t), &fakeRunner{}, &fakeCarrier{})
	app.SetState(state)
	app = resizeWindow(t, app, 80, 10)
	app, _ = press(t, app, key(tea.KeyEnter))
	app, _ = press(t, app, key(tea.KeySpace))
	app = runCheck(t, app)
	app = openStateScreen(t, app)

	if view := frameView(t, app, 10); !strings.Contains(view, "first-snap0.tfstate") {
		t.Errorf("initial state view should show the first snapshot: %q", view)
	}
	for i := 0; i < 8; i++ {
		app, _ = press(t, app, key(tea.KeyDown))
		frameView(t, app, 10)
	}
	if view := app.View().Content; !strings.Contains(view, "third-snap0.tfstate") {
		t.Errorf("state view should follow the cursor into the third stack: %q", view)
	}
}

func TestVerbWindowFollowsCursorPastNotes(t *testing.T) {
	app := tui.New(loadCatalog(t), &fakeRunner{}, &fakeCarrier{})
	app.SetPreflight(&fakePreflight{notes: numberedNotes("notebook", 12)})
	app = resizeWindow(t, app, 80, 8)
	app, _ = press(t, app, key(tea.KeyEnter))
	app, _ = press(t, app, key(tea.KeySpace))
	app = runCheck(t, app)

	if view := frameView(t, app, 8); !strings.Contains(view, "plan") {
		t.Errorf("verb view should show the cursor verb below the notes: %q", view)
	}
	app, _ = press(t, app, key(tea.KeyDown))
	app, _ = press(t, app, key(tea.KeyDown))
	if view := frameView(t, app, 8); !strings.Contains(view, "destroy") {
		t.Errorf("verb view should follow the cursor to destroy: %q", view)
	}
}

func TestMFAFormSurvivesResize(t *testing.T) {
	carrier := &fakeCarrier{
		account:    "123456789012",
		serial:     "arn:aws:iam::123456789012:mfa/alice",
		needsToken: true,
	}
	app := tui.New(loadCatalog(t), &fakeRunner{}, carrier)
	app = resizeWindow(t, app, 80, 6)
	app, _ = press(t, app, key(tea.KeyEnter))
	app, _ = press(t, app, key(tea.KeySpace))
	app = runCheck(t, app)
	if app.Screen() != "mfa" {
		t.Fatalf("screen = %q, want mfa", app.Screen())
	}
	app = resizeWindow(t, app, 80, 6)
	frameView(t, app, 6)
	for _, digit := range "123456" {
		app, _ = press(t, app, textKey(rune(digit)))
	}
	app, submit := press(t, app, key(tea.KeyEnter))
	app = drainCmd(t, app, submit)
	if app.Screen() != "verb" || app.Token() != "123456" {
		t.Errorf("screen = %q token = %q, want verb with the submitted token", app.Screen(), app.Token())
	}
}

const seederCatalog = `version: 1
project: detectai
planes: {floci: {}, aws: {}, dev: {}}
layers:
  - name: infra
    stacks:
      - {name: first, slug: first, driver: terraform, seeder_role: detectai-first-seeder}
    components:
      - {id: first, label: First, stack: first}
  - name: secrets
    stacks:
      - {name: second, slug: second, driver: terraform, seeder_role: detectai-second-seeder}
    components:
      - {id: second, label: Second, stack: second}
`

func TestRunShowsSeederAndStateSections(t *testing.T) {
	events := make(chan engine.Event, 8)
	app := tui.New(loadCatalogContent(t, seederCatalog), &fakeRunner{}, &fakeCarrier{})
	app.SetProgress(events)
	app, _ = press(t, app, key(tea.KeyEnter))
	app, _ = press(t, app, key(tea.KeySpace))
	app, _ = press(t, app, key(tea.KeyDown))
	app, _ = press(t, app, key(tea.KeySpace))
	app = runCheck(t, app)
	app, _ = press(t, app, key(tea.KeyEnter))

	app, _ = press(t, app, engine.Event{Type: "start", Components: []string{"first"}})
	view := app.View().Content
	for _, want := range []string{"SEEDERS", "detectai-first-seeder", "session ready", "STATES"} {
		if !strings.Contains(view, want) {
			t.Errorf("running view should show %q in the seeder/state sections: %q", want, view)
		}
	}
	if states := view[strings.Index(view, "STATES"):]; strings.Contains(states, "working…") {
		t.Errorf("state should stay pending until the engine phase event: %q", view)
	}

	app, _ = press(t, app, engine.Event{Type: "phase", Component: "first", Line: "working…"})
	if view := app.View().Content; !strings.Contains(view, "working…") {
		t.Errorf("phase event should show state working: %q", view)
	}
	app, _ = press(t, app, engine.Event{Type: "phase", Component: "first", Line: "ledger checked"})
	app, _ = press(t, app, engine.Event{Type: "done", Result: engine.Result{Component: "first", Status: "planned"}})
	if view := app.View().Content; !strings.Contains(view, "ledger checked") {
		t.Errorf("finished stack should show its state checked: %q", view)
	}
}

func TestRunLevelStartAndPhaseEventsDriveSpinnersAndStates(t *testing.T) {
	events := make(chan engine.Event, 8)
	app := tui.New(loadCatalogContent(t, seederCatalog), &fakeRunner{}, &fakeCarrier{})
	app.SetProgress(events)
	app = resizeWindow(t, app, 100, 24)
	app, _ = press(t, app, key(tea.KeyEnter))
	app, _ = press(t, app, key(tea.KeySpace))
	app, _ = press(t, app, key(tea.KeyDown))
	app, _ = press(t, app, key(tea.KeySpace))
	app = runCheck(t, app)
	app, _ = press(t, app, key(tea.KeyEnter))
	if app.Screen() != "run" {
		t.Fatalf("screen = %q, want run", app.Screen())
	}

	// One combined level start spins every component in the level.
	app, _ = press(t, app, engine.Event{Type: "start", Components: []string{"first", "second"}})
	view := stripANSI(app.View().Content)
	if n := strings.Count(view, "running"); n != 2 {
		t.Errorf("level start should mark both components running, found %d running rows: %q", n, view)
	}

	// A fast done alone never ticks its stack's state.
	app, _ = press(t, app, engine.Event{Type: "done", Result: engine.Result{Component: "second", Status: "planned"}})
	view = stripANSI(app.View().Content)
	if n := strings.Count(view, "ledger checked"); n != 0 {
		t.Errorf("done event should not tick state, found %d ledger-checked rows: %q", n, view)
	}

	app, _ = press(t, app, engine.Event{Type: "phase", Component: "second", Line: "ledger checked"})
	app, _ = press(t, app, engine.Event{Type: "phase", Component: "first", Line: "snapshot saved"})
	view = stripANSI(app.View().Content)
	if n := strings.Count(view, "ledger checked"); n != 1 {
		t.Errorf("phase event should tick only its own stack's state, found %d: %q", n, view)
	}
	if n := strings.Count(view, "snapshot saved"); n != 1 {
		t.Errorf("snapshot phase should tick the first stack's state, found %d: %q", n, view)
	}
}

func TestStalePhaseEventFromPreviousRunIsDroppedAfterReapply(t *testing.T) {
	events := make(chan engine.Event, 8)
	app := tui.New(loadCatalogContent(t, seederCatalog), &fakeRunner{}, &fakeCarrier{})
	app.SetProgress(events)
	app = resizeWindow(t, app, 100, 24)
	app, _ = press(t, app, key(tea.KeyEnter))
	app, _ = press(t, app, key(tea.KeySpace))
	app, _ = press(t, app, key(tea.KeyDown))
	app, _ = press(t, app, key(tea.KeySpace))
	app = runCheck(t, app)
	app, _ = press(t, app, key(tea.KeyEnter))
	if app.Screen() != "run" {
		t.Fatalf("screen = %q, want run", app.Screen())
	}
	app, _ = press(t, app, engine.Event{Type: "start", Components: []string{"first", "second"}})

	// Abandon the first apply and start a second one. Generations:
	// startRun=1, cancel on Esc=2, second startRun=3.
	app, _ = press(t, app, tea.KeyPressMsg{Code: tea.KeyEsc})
	if app.Screen() != "stacks" {
		t.Fatalf("screen = %q, want stacks after Esc", app.Screen())
	}
	app = runCheck(t, app)
	app, _ = press(t, app, key(tea.KeyEnter))
	if app.Screen() != "run" {
		t.Fatalf("screen = %q, want run for the second apply", app.Screen())
	}
	if view := stripANSI(app.View().Content); strings.Contains(view, "ledger checked") {
		t.Fatalf("second apply should start with state pending: %q", view)
	}

	// A late phase event stamped with the first run's generation (2
	// after the cancel bump) must not tick the new run's state.
	app, _ = press(t, app, engine.Event{Type: "phase", Component: "first", Line: "ledger checked", Gen: 2})
	if view := stripANSI(app.View().Content); strings.Contains(view, "ledger checked") {
		t.Errorf("stale phase event leaked into the second run: %q", view)
	}
	app, _ = press(t, app, engine.Event{Type: "phase", Component: "first", Line: "ledger checked", Gen: 3})
	if view := stripANSI(app.View().Content); !strings.Contains(view, "ledger checked") {
		t.Errorf("current-run phase event should tick state: %q", view)
	}
}

func TestStaleGenerationEventRearmsWaiterForActiveRun(t *testing.T) {
	events := make(chan engine.Event, 8)
	app := tui.New(loadCatalog(t), &fakeRunner{}, &fakeCarrier{})
	app.SetProgress(events)
	app, _ = press(t, app, key(tea.KeyEnter))
	app, _ = press(t, app, key(tea.KeySpace))
	app = runCheck(t, app)
	app, _ = press(t, app, key(tea.KeyEnter))
	if app.Screen() != "run" {
		t.Fatalf("screen = %q, want run", app.Screen())
	}

	// A stale-generation event is dropped, but its delivery spent
	// the one outstanding waitForEventGen: the model must arm a
	// replacement waiter or no later event (including complete)
	// can ever arrive and the run freezes on pending.
	app, cmd := press(t, app, engine.Event{Type: "start", Components: []string{"first"}, Gen: 99})
	if cmd == nil {
		t.Fatal("stale event during an active run should re-arm the event waiter")
	}
	if view := stripANSI(app.View().Content); !strings.Contains(view, "pending") {
		t.Errorf("stale start event should not mark the row running: %q", view)
	}

	app, _ = press(t, app, engine.Event{Type: "start", Components: []string{"first"}})
	if view := stripANSI(app.View().Content); !strings.Contains(view, "running") {
		t.Errorf("current-run start event should mark the row running: %q", view)
	}
}

func TestFlociPlanPreparesSessionOnly(t *testing.T) {
	carrier := &fakeCarrier{}
	app := tui.New(loadCatalogContent(t, seederCatalog), &fakeRunner{}, carrier)
	app = resizeWindow(t, app, 100, 24)
	app, _ = press(t, app, key(tea.KeyEnter))
	app, _ = press(t, app, key(tea.KeySpace))
	app, _ = press(t, app, key(tea.KeyDown))
	app, _ = press(t, app, key(tea.KeySpace))
	app = runCheck(t, app)
	app, cmd := press(t, app, key(tea.KeyEnter))
	if app.Screen() != "run" {
		t.Fatalf("screen = %q, want run", app.Screen())
	}
	// Before the first engine event the seeder phase already shows
	// carrier preparation in flight instead of a frozen pending.
	if view := stripANSI(app.View().Content); !strings.Contains(view, "working…") || !strings.Contains(view, "preparing sessions") {
		t.Errorf("run view should show preparation in flight: %q", view)
	}
	app = drainCmd(t, app, cmd)
	if len(carrier.sessionOnlyPrepares) != 1 || len(carrier.prepares) != 0 {
		t.Errorf("floci plan should prepare session-only: sessionOnly=%+v prepares=%+v", carrier.sessionOnlyPrepares, carrier.prepares)
	}
}

func TestDestroyWithNoLedgerSkipsPrepare(t *testing.T) {
	carrier := &fakeCarrier{}
	runner := &fakeRunner{results: []engine.Result{{Component: "first", Status: "destroyed"}}}
	app := tui.New(loadCatalog(t), runner, carrier)
	app.SetState(&fakeState{view: []engine.StackState{{Stack: "first", LedgerPresent: false}}})
	app, _ = press(t, app, key(tea.KeyEnter))
	app, _ = press(t, app, key(tea.KeySpace))
	app = runCheck(t, app)
	app, _ = press(t, app, key(tea.KeyDown))
	app, _ = press(t, app, key(tea.KeyDown))
	app, _ = press(t, app, key(tea.KeyEnter))
	if app.Screen() != "destroy-options" {
		t.Fatalf("screen after choosing destroy = %q, want destroy-options", app.Screen())
	}
	app, _ = press(t, app, tea.KeyPressMsg{Code: tea.KeySpace, Text: " "})
	app, cmd := press(t, app, key(tea.KeyEnter))
	app = drainCmd(t, app, cmd)
	if app.Screen() != "run" {
		t.Fatalf("screen after submitting options = %q, want run", app.Screen())
	}
	if len(carrier.prepares) != 0 || len(carrier.sessionOnlyPrepares) != 0 {
		t.Errorf("destroy with no ledger should skip carrier prepare: prepares=%+v sessionOnly=%+v", carrier.prepares, carrier.sessionOnlyPrepares)
	}
	if len(runner.components) == 0 {
		t.Errorf("runner should still run the destroy: components=%v", runner.components)
	}
}

func TestRunBarReachesHundredPercentOnCompleteEvent(t *testing.T) {
	events := make(chan engine.Event, 8)
	app := tui.New(loadCatalog(t), &fakeRunner{}, &fakeCarrier{})
	app.SetProgress(events)
	app, _ = press(t, app, key(tea.KeyEnter))
	app, _ = press(t, app, key(tea.KeySpace))
	app, _ = press(t, app, key(tea.KeyDown))
	app, _ = press(t, app, key(tea.KeySpace))
	app = runCheck(t, app)
	app, _ = press(t, app, key(tea.KeyEnter))
	if app.Screen() != "run" {
		t.Fatalf("screen = %q, want run", app.Screen())
	}

	app, _ = press(t, app, engine.Event{Type: "start", Components: []string{"first", "second"}})
	app, _ = press(t, app, engine.Event{Type: "done", Result: engine.Result{Component: "first", Status: "planned"}})
	if view := app.View().Content; !strings.Contains(view, "1/2") || strings.Contains(view, "100%") {
		t.Errorf("running view should show 1/2 without 100%%: %q", view)
	}

	app, _ = press(t, app, engine.Event{Type: "complete", Results: []engine.Result{
		{Component: "first", Status: "planned"},
		{Component: "second", Status: "planned"},
	}})
	view := app.View().Content
	for _, want := range []string{"100%", "2/2"} {
		if !strings.Contains(view, want) {
			t.Errorf("finished view should show %q: %q", want, view)
		}
	}
}

func TestRunBarReachesHundredPercentOnResultMessage(t *testing.T) {
	runner := &fakeRunner{results: []engine.Result{
		{Component: "first", Status: "planned"},
		{Component: "second", Status: "planned"},
	}}
	app := tui.New(loadCatalog(t), runner, &fakeCarrier{})
	app, _ = press(t, app, key(tea.KeyEnter))
	app, _ = press(t, app, key(tea.KeySpace))
	app, _ = press(t, app, key(tea.KeyDown))
	app, _ = press(t, app, key(tea.KeySpace))
	app = runCheck(t, app)
	app, cmd := press(t, app, key(tea.KeyEnter))
	if cmd == nil {
		t.Fatal("confirming verb should start a run")
	}
	app = drainCmd(t, app, cmd)
	if app.Screen() != "run" {
		t.Fatalf("screen = %q, want run", app.Screen())
	}

	view := app.View().Content
	for _, want := range []string{"100%", "2/2"} {
		if !strings.Contains(view, want) {
			t.Errorf("finished view should show %q: %q", want, view)
		}
	}
}

func TestRunBarAnimationSurvivesResize(t *testing.T) {
	events := make(chan engine.Event, 8)
	app := tui.New(loadCatalog(t), &fakeRunner{}, &fakeCarrier{})
	app.SetProgress(events)
	app, _ = press(t, app, key(tea.KeyEnter))
	app, _ = press(t, app, key(tea.KeySpace))
	app, _ = press(t, app, key(tea.KeyDown))
	app, _ = press(t, app, key(tea.KeySpace))
	app = runCheck(t, app)
	app, _ = press(t, app, key(tea.KeyEnter))
	if app.Screen() != "run" {
		t.Fatalf("screen = %q, want run", app.Screen())
	}

	app, _ = press(t, app, engine.Event{Type: "start", Components: []string{"first", "second"}})
	app, _ = press(t, app, engine.Event{Type: "done", Result: engine.Result{Component: "first", Status: "planned"}})

	app, cmd := press(t, app, tea.WindowSizeMsg{Width: 80, Height: 24})
	if cmd == nil {
		t.Fatal("resize during run should restart bar animation")
	}
	next := cmd
	for range 180 {
		if next == nil {
			break
		}
		msg := next()
		if batch, ok := msg.(tea.BatchMsg); ok {
			if len(batch) == 0 {
				break
			}
			msg = batch[0]()
		}
		if msg == nil {
			break
		}
		app, next = press(t, app, msg)
		if strings.Contains(app.View().Content, "50%") {
			break
		}
	}
	if view := app.View().Content; !strings.Contains(view, "50%") || !strings.Contains(view, "1/2") {
		t.Errorf("running view after resize should animate to 50%% and show 1/2: %q", view)
	}
}

func TestRunSkippedResultShowsCrossCircle(t *testing.T) {
	events := make(chan engine.Event, 8)
	app := tui.New(loadCatalogContent(t, seederCatalog), &fakeRunner{}, &fakeCarrier{})
	app.SetProgress(events)
	app, _ = press(t, app, key(tea.KeyEnter))
	app, _ = press(t, app, key(tea.KeySpace))
	app = runCheck(t, app)
	app, _ = press(t, app, key(tea.KeyEnter))

	app, _ = press(t, app, engine.Event{Type: "start", Components: []string{"first"}})
	app, _ = press(t, app, engine.Event{Type: "done", Result: engine.Result{Component: "first", Status: "skipped"}})
	view := stripANSI(app.View().Content)
	if !strings.Contains(view, "⊘ First") || strings.Contains(view, "✓ First") {
		t.Errorf("skipped component should show the cross-circle, not a tick: %q", view)
	}
}

func TestRunDestroySectionsShowPurgeAndDrop(t *testing.T) {
	runner := &fakeRunner{results: []engine.Result{{
		Component: "first", Status: "destroyed", PurgedVersions: 2, LocalSnapshotsRemoved: 3,
		Cleanup: engine.CleanupOutcome{Purge: "ok", DropSeeder: "ok", LocalSnapshots: "ok"},
		Notes: []string{
			"purged state bucket detectai-first-tfstate-000000000000 (2 object versions)",
			"removed 3 local snapshots for first/floci",
			"dropped seeder role detectai-first-seeder",
		},
	}}}
	app := tui.New(loadCatalogContent(t, seederCatalog), runner, &fakeCarrier{})
	app, _ = press(t, app, key(tea.KeyEnter))
	app, _ = press(t, app, key(tea.KeySpace))
	app = runCheck(t, app)
	app, _ = press(t, app, key(tea.KeyDown))
	app, _ = press(t, app, key(tea.KeyDown))

	app, _ = press(t, app, key(tea.KeyEnter))
	if app.Screen() != "destroy-options" {
		t.Fatalf("screen after choosing destroy = %q, want destroy-options", app.Screen())
	}
	app, _ = press(t, app, tea.KeyPressMsg{Code: tea.KeySpace, Text: " "})
	app, _ = press(t, app, key(tea.KeyDown))
	app, _ = press(t, app, tea.KeyPressMsg{Code: tea.KeySpace, Text: " "})
	app, cmd := press(t, app, key(tea.KeyEnter))
	app = drainCmd(t, app, cmd)

	if !runner.runOpts.Destroy.PurgeState || !runner.runOpts.Destroy.DropSeeder {
		t.Fatalf("destroy options = %+v, want purge and drop seeder", runner.runOpts.Destroy)
	}
	view := app.View().Content
	for _, want := range []string{"SEEDERS", "detectai-first-seeder", "dropped", "STATES", "purged · 2 versions removed · 3 local snapshots removed"} {
		if !strings.Contains(view, want) {
			t.Errorf("destroy view should show %q: %q", want, view)
		}
	}
	for _, dup := range []string{"purged state bucket", "removed 3 local snapshots", "dropped seeder role"} {
		if strings.Contains(view, dup) {
			t.Errorf("component notes should not repeat the section fact %q: %q", dup, view)
		}
	}
}

func TestDestroyOptionsShowAllOptionsAtOnce(t *testing.T) {
	for _, height := range []int{24, 12} {
		app := tui.New(loadCatalog(t), &fakeRunner{}, &fakeCarrier{})
		app = resizeWindow(t, app, 80, height)
		app, _ = press(t, app, key(tea.KeyEnter))
		app, _ = press(t, app, key(tea.KeySpace))
		app = runCheck(t, app)
		app, _ = press(t, app, key(tea.KeyDown))
		app, _ = press(t, app, key(tea.KeyDown))
		app, _ = press(t, app, key(tea.KeyEnter))
		if app.Screen() != "destroy-options" {
			t.Fatalf("height %d: screen after choosing destroy = %q, want destroy-options", height, app.Screen())
		}

		app, _ = press(t, app, key(tea.KeyDown))
		app, _ = press(t, app, key(tea.KeyDown))
		view := stripANSI(app.View().Content)
		for _, want := range []string{"Purge state bucket", "Drop seeder role", "Force-delete secret"} {
			if !strings.Contains(view, want) {
				t.Errorf("height %d: destroy options should all be visible at once, missing %q: %q", height, want, view)
			}
		}
	}
}

func TestRunDestroyForceDeleteOptionWired(t *testing.T) {
	runner := &fakeRunner{results: []engine.Result{{Component: "first", Status: "destroyed"}}}
	app := tui.New(loadCatalogContent(t, seederCatalog), runner, &fakeCarrier{})
	app, _ = press(t, app, key(tea.KeyEnter))
	app, _ = press(t, app, key(tea.KeySpace))
	app = runCheck(t, app)
	app, _ = press(t, app, key(tea.KeyDown))
	app, _ = press(t, app, key(tea.KeyDown))
	app, _ = press(t, app, key(tea.KeyEnter))
	if app.Screen() != "destroy-options" {
		t.Fatalf("screen after choosing destroy = %q, want destroy-options", app.Screen())
	}

	app, _ = press(t, app, tea.KeyPressMsg{Code: tea.KeySpace, Text: " "})
	app, _ = press(t, app, key(tea.KeyDown))
	app, _ = press(t, app, tea.KeyPressMsg{Code: tea.KeySpace, Text: " "})
	app, _ = press(t, app, key(tea.KeyDown))
	app, _ = press(t, app, tea.KeyPressMsg{Code: tea.KeySpace, Text: " "})
	app, cmd := press(t, app, key(tea.KeyEnter))
	app = drainCmd(t, app, cmd)

	if !runner.runOpts.Destroy.PurgeState || !runner.runOpts.Destroy.DropSeeder || !runner.runOpts.Destroy.ForceDelete {
		t.Errorf("destroy options = %+v, want purge, drop seeder and force-delete", runner.runOpts.Destroy)
	}
}

func TestRunDuplicateStackErrorShownOnce(t *testing.T) {
	events := make(chan engine.Event, 8)
	app := tui.New(loadCatalogContent(t, manyComponentsCatalog(t, 2)), &fakeRunner{}, &fakeCarrier{})
	app.SetProgress(events)
	app, _ = press(t, app, key(tea.KeyEnter))
	app, _ = press(t, app, key(tea.KeySpace))
	app, _ = press(t, app, key(tea.KeyDown))
	app, _ = press(t, app, key(tea.KeySpace))
	app = runCheck(t, app)
	app, _ = press(t, app, key(tea.KeyEnter))

	app, _ = press(t, app, engine.Event{Type: "start", Components: []string{"c01", "c02"}})
	boom := errors.New("boom")
	app, _ = press(t, app, engine.Event{Type: "done", Result: engine.Result{Component: "c01", Status: "failed", Err: boom}})
	app, _ = press(t, app, engine.Event{Type: "done", Result: engine.Result{Component: "c02", Status: "failed", Err: boom}})
	view := stripANSI(app.View().Content)
	if got := strings.Count(view, "boom"); got != 1 {
		t.Errorf("identical stack error should show once, shown %d times: %q", got, view)
	}
	for _, want := range []string{"Item01", "Item02"} {
		if !strings.Contains(view, want) {
			t.Errorf("run view should still list %q: %q", want, view)
		}
	}
}

func TestRunDestroyFailureBeforeCleanupShowsNotAttempted(t *testing.T) {
	runner := &fakeRunner{results: []engine.Result{{Component: "first", Status: "failed", Err: errors.New("boom")}}}
	app := tui.New(loadCatalogContent(t, seederCatalog), runner, &fakeCarrier{})
	app, _ = press(t, app, key(tea.KeyEnter))
	app, _ = press(t, app, key(tea.KeySpace))
	app = runCheck(t, app)
	app, _ = press(t, app, key(tea.KeyDown))
	app, _ = press(t, app, key(tea.KeyDown))
	app, _ = press(t, app, key(tea.KeyEnter))
	if app.Screen() != "destroy-options" {
		t.Fatalf("screen after choosing destroy = %q, want destroy-options", app.Screen())
	}
	app, _ = press(t, app, tea.KeyPressMsg{Code: tea.KeySpace, Text: " "})
	app, _ = press(t, app, key(tea.KeyDown))
	app, _ = press(t, app, tea.KeyPressMsg{Code: tea.KeySpace, Text: " "})
	app, cmd := press(t, app, key(tea.KeyEnter))
	app = drainCmd(t, app, cmd)

	view := stripANSI(app.View().Content)
	if !strings.Contains(view, "not attempted") {
		t.Errorf("phases should say not attempted when cleanup never ran: %q", view)
	}
	for _, dup := range []string{"drop failed", "not purged"} {
		if strings.Contains(view, dup) {
			t.Errorf("phases should not claim %q when cleanup never ran: %q", dup, view)
		}
	}
	if !strings.Contains(view, "finished with errors (1 failed)") {
		t.Errorf("done line should count failures: %q", view)
	}
}

func TestRunDestroyWithNoLedgerSkipsPrepareAndShowsAlreadyGone(t *testing.T) {
	runner := &fakeRunner{results: []engine.Result{{
		Component: "first", Status: "skipped", StateAlreadyGone: true,
		Cleanup: engine.CleanupOutcome{Purge: "ok", DropSeeder: "already gone"},
	}}}
	carrier := &fakeCarrier{}
	state := &fakeState{view: []engine.StackState{{Stack: "first", Slug: "first"}}}
	app := tui.New(loadCatalogContent(t, seederCatalog), runner, carrier)
	app.SetState(state)
	app, _ = press(t, app, key(tea.KeyEnter))
	app, _ = press(t, app, key(tea.KeySpace))
	app = runCheck(t, app)
	app, _ = press(t, app, key(tea.KeyDown))
	app, _ = press(t, app, key(tea.KeyDown))

	app, _ = press(t, app, key(tea.KeyEnter))
	if app.Screen() != "destroy-options" {
		t.Fatalf("screen after choosing destroy = %q, want destroy-options", app.Screen())
	}
	app, _ = press(t, app, tea.KeyPressMsg{Code: tea.KeySpace, Text: " "})
	app, _ = press(t, app, key(tea.KeyDown))
	app, _ = press(t, app, tea.KeyPressMsg{Code: tea.KeySpace, Text: " "})
	app, cmd := press(t, app, key(tea.KeyEnter))
	app = drainCmd(t, app, cmd)

	if len(carrier.prepares) != 0 {
		t.Errorf("destroy with no ledger should not prepare (it recreates seeders just to drop them): %+v", carrier.prepares)
	}
	view := stripANSI(app.View().Content)
	if !strings.Contains(view, "already gone") {
		t.Errorf("destroy view should show already gone phases: %q", view)
	}
	for _, dup := range []string{"dropped", "purged ·"} {
		if strings.Contains(view, dup) {
			t.Errorf("destroy view should not claim %q when nothing existed: %q", dup, view)
		}
	}
}

func TestDestroyWithUnverifiableLedgerUsesSessionOnlyPrepare(t *testing.T) {
	carrier := &fakeCarrier{}
	runner := &fakeRunner{results: []engine.Result{{Component: "first", Status: "skipped"}}}
	state := &fakeState{view: []engine.StackState{{Stack: "first", Slug: "first", Err: "emulator unreachable at http://localhost:4566"}}}
	app := tui.New(loadCatalogContent(t, seederCatalog), runner, carrier)
	app.SetState(state)
	app, _ = press(t, app, key(tea.KeyEnter))
	app, _ = press(t, app, key(tea.KeySpace))
	app = runCheck(t, app)
	app, _ = press(t, app, key(tea.KeyDown))
	app, _ = press(t, app, key(tea.KeyDown))

	app, _ = press(t, app, key(tea.KeyEnter))
	app, _ = press(t, app, tea.KeyPressMsg{Code: tea.KeySpace, Text: " "})
	app, _ = press(t, app, key(tea.KeyDown))
	app, _ = press(t, app, tea.KeyPressMsg{Code: tea.KeySpace, Text: " "})
	app, cmd := press(t, app, key(tea.KeyEnter))
	app = drainCmd(t, app, cmd)

	if len(carrier.prepares) != 0 {
		t.Errorf("destroy with unverifiable ledger must not converge a seeder: %+v", carrier.prepares)
	}
	if len(carrier.sessionOnlyPrepares) != 1 || len(carrier.sessionOnlyPrepares[0].stacks) != 1 || carrier.sessionOnlyPrepares[0].stacks[0] != "first" {
		t.Errorf("destroy with unverifiable ledger should session-prepare first: %+v", carrier.sessionOnlyPrepares)
	}
	if len(runner.components) == 0 {
		t.Errorf("runner should still run the destroy: components=%v", runner.components)
	}
}

func TestDestroyPrepareFailureLeavesNoPendingRows(t *testing.T) {
	carrier := &fakeCarrier{prepareErr: errors.New("boom prepare")}
	state := &fakeState{view: []engine.StackState{{Stack: "first", Slug: "first", LedgerPresent: true}}}
	app := tui.New(loadCatalogContent(t, seederCatalog), &fakeRunner{}, carrier)
	app.SetState(state)
	app, _ = press(t, app, key(tea.KeyEnter))
	app, _ = press(t, app, key(tea.KeySpace))
	app = runCheck(t, app)
	app, _ = press(t, app, key(tea.KeyDown))
	app, _ = press(t, app, key(tea.KeyDown))

	app, _ = press(t, app, key(tea.KeyEnter))
	app, cmd := press(t, app, key(tea.KeyEnter))
	app = drainCmd(t, app, cmd)

	if app.Screen() != "run" {
		t.Fatalf("screen = %q, want run", app.Screen())
	}
	view := stripANSI(app.View().Content)
	if strings.Contains(view, "pending") {
		t.Errorf("finished run view should not show pending rows: %q", view)
	}
	if !strings.Contains(view, "failed") {
		t.Errorf("finished view should show the failed preparation: %q", view)
	}
}

func TestRunDevPlaneHidesSeederAndStateSections(t *testing.T) {
	events := make(chan engine.Event, 8)
	app := tui.New(loadCatalogContent(t, seederCatalog), &fakeRunner{}, &fakeCarrier{})
	app.SetProgress(events)
	app, _ = press(t, app, key(tea.KeyDown))
	app, _ = press(t, app, key(tea.KeyDown))
	app, _ = press(t, app, key(tea.KeyEnter))
	app, _ = press(t, app, key(tea.KeySpace))
	app = runCheck(t, app)
	app, _ = press(t, app, key(tea.KeyEnter))

	app, _ = press(t, app, engine.Event{Type: "start", Components: []string{"first"}})
	app, _ = press(t, app, engine.Event{Type: "done", Result: engine.Result{Component: "first", Status: "planned"}})
	if view := app.View().Content; strings.Contains(view, "SEEDERS") || strings.Contains(view, "STATES") {
		t.Errorf("dev run view should not show seeder/state sections: %q", view)
	}
}

func TestStateScreenShowsSeeders(t *testing.T) {
	state := &fakeState{view: []engine.StackState{
		{Stack: "first", Slug: "first", LedgerPresent: true, SeederRole: "detectai-first-seeder", SessionCached: true, Versions: 4},
		{Stack: "second", Slug: "second", LedgerPresent: false, SeederRole: "detectai-second-seeder", Versions: 1},
	}}
	carrier := &fakeCarrier{}
	app := tui.New(loadCatalog(t), &fakeRunner{}, carrier)
	app.SetState(state)
	app, _ = press(t, app, key(tea.KeyEnter))
	app, _ = press(t, app, key(tea.KeySpace))
	app = runCheck(t, app)
	app = openStateScreen(t, app)

	if len(carrier.prepares) != 0 {
		t.Errorf("state screen must not run full prepare (it recreates dropped seeders): %+v", carrier.prepares)
	}
	if len(carrier.sessionOnlyPrepares) != 1 {
		t.Errorf("state screen should run session-only prepare once: %+v", carrier.sessionOnlyPrepares)
	}
	view := app.View().Content
	for _, want := range []string{"SEEDERS", "detectai-first-seeder", "session cached", "detectai-second-seeder", "no session", "4 versions"} {
		if !strings.Contains(view, want) {
			t.Errorf("state view should show %q in the seeders section: %q", want, view)
		}
	}
	if strings.Contains(view, "1 versions") {
		t.Errorf("state view should not show a version count of 1: %q", view)
	}
	plain := stripANSI(view)
	if !strings.Contains(plain, "second  ledger empty · snapshots none") {
		t.Errorf("empty stack should render as a neutral empty ledger with no snapshots: %q", plain)
	}
	if strings.Contains(plain, "EMPTY") || strings.Contains(plain, "detectai-second-tfstate") {
		t.Errorf("empty stack should not render an alarming EMPTY or the bucket path: %q", plain)
	}
}
