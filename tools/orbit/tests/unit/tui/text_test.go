package tui_test

import (
	"errors"
	"regexp"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/engine"
	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/tui"
)

var ansiRE = regexp.MustCompile("\x1b\\[[0-9;?]*[a-zA-Z]")

func stripANSI(s string) string {
	return ansiRE.ReplaceAllString(s, "")
}

func TestRunViewTruncatesLongErrorAndNotesAtNarrowWidth(t *testing.T) {
	longErr := errors.New(strings.Repeat("boom-detail ", 40) + "\nsecond failure line\nthird failure line\nfourth failure line\nfifth failure line\nsixth failure line")
	var notes []string
	for i := 1; i <= 10; i++ {
		notes = append(notes, strings.Repeat("note-padding ", 8)+strings.Repeat("x", i))
	}
	runner := &fakeRunner{results: []engine.Result{{
		Component: "first",
		Stack:     "first",
		Status:    "failed",
		Err:       longErr,
		Notes:     notes,
	}}}
	app := tui.New(loadCatalog(t), runner, &fakeCarrier{})
	app = resizeWindow(t, app, 40, 24)
	app, _ = press(t, app, key(tea.KeyEnter))
	app, _ = press(t, app, key(tea.KeySpace))
	app = runCheck(t, app)
	app, cmd := press(t, app, key(tea.KeyEnter))
	app = drainCmd(t, app, cmd)
	if app.Screen() != "run" {
		t.Fatalf("screen = %q, want run", app.Screen())
	}

	view := stripANSI(app.View().Content)
	for _, line := range strings.Split(view, "\n") {
		if n := len([]rune(strings.TrimRight(line, " "))); n > 40 {
			t.Errorf("rendered line exceeds 40 cols (%d): %q", n, line)
		}
	}
	if strings.Contains(view, strings.Repeat("boom-detail ", 10)) {
		t.Errorf("full error text leaked into the run view: %q", view)
	}
	if !strings.Contains(view, "more lines") {
		t.Errorf("capped error should end with a '+N more lines' tail: %q", view)
	}
	if !strings.Contains(view, "+6 more notes") {
		t.Errorf("notes should be capped with an overflow count: %q", view)
	}
}

func TestRunViewCapsLongSingleLineErrorAtWideWidth(t *testing.T) {
	longErr := errors.New("--purge-state " + strings.Repeat("some longer explanation detail ", 12))
	runner := &fakeRunner{results: []engine.Result{{
		Component: "first",
		Stack:     "first",
		Status:    "failed",
		Err:       longErr,
	}}}
	app := tui.New(loadCatalog(t), runner, &fakeCarrier{})
	app = resizeWindow(t, app, 200, 24)
	app, _ = press(t, app, key(tea.KeyEnter))
	app, _ = press(t, app, key(tea.KeySpace))
	app = runCheck(t, app)
	app, cmd := press(t, app, key(tea.KeyEnter))
	app = drainCmd(t, app, cmd)
	if app.Screen() != "run" {
		t.Fatalf("screen = %q, want run", app.Screen())
	}

	view := stripANSI(app.View().Content)
	if strings.Contains(view, strings.Repeat("some longer explanation detail ", 6)) {
		t.Errorf("full long error leaked into the wide run view: %q", view)
	}
	for _, line := range strings.Split(view, "\n") {
		if n := len([]rune(strings.TrimRight(line, " "))); n > 140 {
			t.Errorf("rendered line exceeds the error cap budget (%d runes): %q", n, line)
		}
	}
}

func TestCheckErrorDoesNotRenderDummyRunScreen(t *testing.T) {
	carrier := &fakeCarrier{checkErr: errors.New("identity exploded repeatedly " + strings.Repeat("detail ", 30))}
	app := tui.New(loadCatalog(t), &fakeRunner{}, carrier)
	app = resizeWindow(t, app, 40, 24)
	app, _ = press(t, app, key(tea.KeyEnter))
	app, _ = press(t, app, key(tea.KeySpace))
	app = runCheck(t, app)

	if app.Screen() != "check" {
		t.Fatalf("screen = %q, want check", app.Screen())
	}
	view := stripANSI(app.View().Content)
	if strings.Contains(view, "0/0") || strings.Contains(view, "Plan on") {
		t.Errorf("check error should not render a dummy run screen: %q", view)
	}
	for _, line := range strings.Split(view, "\n") {
		if n := len([]rune(strings.TrimRight(line, " "))); n > 40 {
			t.Errorf("rendered line exceeds 40 cols (%d): %q", n, line)
		}
	}
}
