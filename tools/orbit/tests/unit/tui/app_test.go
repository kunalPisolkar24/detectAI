package tui_test

import (
	"errors"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/engine"
	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/tui"
)

func TestNavigationAndSelection(t *testing.T) {
	app := tui.New(loadCatalog(t), &fakeRunner{}, &fakeAccountResolver{})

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
	app, _ = press(t, app, key(tea.KeyEnter))
	if app.Screen() != "verb" {
		t.Errorf("screen = %q, want verb", app.Screen())
	}
}

func TestRunProducesSummary(t *testing.T) {
	runner := &fakeRunner{results: []engine.Result{{Stack: "first", Status: "applied"}}}
	accounts := &fakeAccountResolver{account: "123456789012"}
	app := tui.New(loadCatalog(t), runner, accounts)
	app, _ = press(t, app, key(tea.KeyDown))
	app, _ = press(t, app, key(tea.KeyEnter))
	app, _ = press(t, app, key(tea.KeySpace))
	app, _ = press(t, app, key(tea.KeyEnter))
	app, _ = press(t, app, key(tea.KeyDown))
	app, _ = press(t, app, key(tea.KeyDown))

	app, cmd := press(t, app, key(tea.KeyEnter))
	if cmd == nil {
		t.Fatal("entering the verb screen should start a run")
	}
	app, _ = press(t, app, cmd())

	if app.Screen() != "summary" {
		t.Errorf("screen = %q, want summary", app.Screen())
	}
	if len(app.Results()) != 1 || app.Results()[0].Stack != "first" {
		t.Errorf("results = %+v", app.Results())
	}
	if runner.plane != "aws" || runner.verb != "destroy" {
		t.Errorf("runner got plane=%q verb=%q", runner.plane, runner.verb)
	}
	if len(runner.stacks) != 1 || runner.stacks[0] != "first" {
		t.Errorf("runner got stacks %v", runner.stacks)
	}
	if runner.account != "123456789012" {
		t.Errorf("account = %q", runner.account)
	}
	if len(accounts.planes) != 1 || accounts.planes[0] != "aws" {
		t.Errorf("account resolver got planes %v", accounts.planes)
	}
	if view := app.View().Content; !strings.Contains(view, "applied") {
		t.Errorf("summary view does not show the result: %q", view)
	}
}

func TestAccountResolutionErrorSurfaces(t *testing.T) {
	accounts := &fakeAccountResolver{err: errors.New("no AWS identity")}
	app := tui.New(loadCatalog(t), &fakeRunner{}, accounts)
	app, _ = press(t, app, key(tea.KeyEnter))
	app, _ = press(t, app, key(tea.KeySpace))
	app, _ = press(t, app, key(tea.KeyEnter))

	app, cmd := press(t, app, key(tea.KeyEnter))
	if cmd == nil {
		t.Fatal("entering the verb screen should start a run")
	}
	app, _ = press(t, app, cmd())

	if app.Screen() != "summary" {
		t.Errorf("screen = %q, want summary", app.Screen())
	}
	if view := app.View().Content; !strings.Contains(view, "no AWS identity") {
		t.Errorf("summary does not show the account error: %q", view)
	}
}

func TestEscapeGoesBack(t *testing.T) {
	app := tui.New(loadCatalog(t), &fakeRunner{}, &fakeAccountResolver{})
	app, _ = press(t, app, key(tea.KeyEnter))
	app, _ = press(t, app, key(tea.KeySpace))
	app, _ = press(t, app, key(tea.KeyEnter))
	if app.Screen() != "verb" {
		t.Fatalf("screen = %q, want verb", app.Screen())
	}
	app, _ = press(t, app, key(tea.KeyEsc))
	if app.Screen() != "stacks" {
		t.Errorf("screen after esc = %q, want stacks", app.Screen())
	}
}

func TestQuitCommand(t *testing.T) {
	app := tui.New(loadCatalog(t), &fakeRunner{}, &fakeAccountResolver{})
	_, cmd := press(t, app, key('q'))
	if cmd == nil {
		t.Fatal("q should return a quit command")
	}
	if _, ok := cmd().(tea.QuitMsg); !ok {
		t.Errorf("quit command produced %T", cmd())
	}
}

func TestStacksViewShowsCatalog(t *testing.T) {
	app := tui.New(loadCatalog(t), &fakeRunner{}, &fakeAccountResolver{})
	app, _ = press(t, app, key(tea.KeyEnter))
	view := app.View().Content
	for _, name := range []string{"first", "second"} {
		if !strings.Contains(view, name) {
			t.Errorf("view does not show %q: %q", name, view)
		}
	}
}
