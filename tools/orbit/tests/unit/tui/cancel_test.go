package tui_test

import (
	"context"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/engine"
	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/manifest"
	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/tui"
)

type blockingRunner struct {
	started   chan struct{}
	cancelled chan struct{}
}

func (f *blockingRunner) Run(ctx context.Context, _ []manifest.Component, _, _, _ string, _ ...engine.RunOptions) ([]engine.Result, error) {
	close(f.started)
	<-ctx.Done()
	close(f.cancelled)
	return nil, ctx.Err()
}

func TestEscDuringRunCancelsRunnerAndIgnoresLateResult(t *testing.T) {
	runner := &blockingRunner{started: make(chan struct{}), cancelled: make(chan struct{})}
	app := tui.New(loadCatalog(t), runner, &fakeCarrier{})

	app, _ = press(t, app, tea.KeyPressMsg{Code: tea.KeyEnter})
	app, _ = press(t, app, textKey(' '))
	app, cmd := press(t, app, tea.KeyPressMsg{Code: tea.KeyEnter})
	app = drainCmd(t, app, cmd)
	if app.Screen() != "verb" {
		t.Fatalf("screen = %q, want verb after check", app.Screen())
	}

	_, cmd = press(t, app, tea.KeyPressMsg{Code: tea.KeyEnter})
	if cmd == nil {
		t.Fatal("startRun returned no cmd")
	}
	batch, ok := cmd().(tea.BatchMsg)
	if !ok {
		t.Fatalf("startRun cmd = %T, want BatchMsg", cmd())
	}
	var runMsg tea.Msg
	done := make(chan tea.Msg, 1)
	for _, sub := range batch {
		if sub == nil {
			continue
		}
		go func(c tea.Cmd) { done <- c() }(sub)
	}
	select {
	case <-runner.started:
	case <-time.After(2 * time.Second):
		t.Fatal("runner did not start")
	}

	app, _ = press(t, app, tea.KeyPressMsg{Code: tea.KeyEsc})
	if app.Screen() != "stacks" {
		t.Fatalf("screen = %q, want stacks after Esc from run", app.Screen())
	}
	select {
	case <-runner.cancelled:
	case <-time.After(2 * time.Second):
		t.Fatal("runner context was not cancelled by Esc")
	}

	// The abandoned run's late result must not resurrect the run screen.
	select {
	case msg := <-done:
		if msg != nil {
			app, _ = press(t, app, msg)
		}
	case <-time.After(2 * time.Second):
	}
	if app.Screen() != "stacks" {
		t.Errorf("screen = %q, want stacks (stale result ignored)", app.Screen())
	}
	_ = runMsg
}
