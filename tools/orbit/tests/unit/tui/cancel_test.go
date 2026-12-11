package tui_test

import (
	"context"
	"sync"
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

type serialRunner struct {
	entered     chan int
	release     chan struct{}
	mu          sync.Mutex
	calls       int
	inflight    int
	maxInflight int
}

func (f *serialRunner) Run(_ context.Context, _ []manifest.Component, _, _, _ string, _ ...engine.RunOptions) ([]engine.Result, error) {
	f.mu.Lock()
	f.calls++
	n := f.calls
	f.inflight++
	if f.inflight > f.maxInflight {
		f.maxInflight = f.inflight
	}
	f.mu.Unlock()
	f.entered <- n
	<-f.release
	f.mu.Lock()
	f.inflight--
	f.mu.Unlock()
	return nil, nil
}

func (f *serialRunner) maxSeen() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.maxInflight
}

func execBatch(cmd tea.Cmd) {
	batch, ok := cmd().(tea.BatchMsg)
	if !ok {
		return
	}
	for _, sub := range batch {
		if sub == nil {
			continue
		}
		go func(c tea.Cmd) { _ = c() }(sub)
	}
}

func TestSecondRunWaitsForFirstToUnwind(t *testing.T) {
	runner := &serialRunner{entered: make(chan int, 4), release: make(chan struct{})}
	app := tui.New(loadCatalog(t), runner, &fakeCarrier{})

	app, _ = press(t, app, tea.KeyPressMsg{Code: tea.KeyEnter})
	app, _ = press(t, app, textKey(' '))
	app, cmd := press(t, app, tea.KeyPressMsg{Code: tea.KeyEnter})
	app = drainCmd(t, app, cmd)
	if app.Screen() != "verb" {
		t.Fatalf("screen = %q, want verb after check", app.Screen())
	}
	_, cmd = press(t, app, tea.KeyPressMsg{Code: tea.KeyEnter})
	execBatch(cmd)
	select {
	case n := <-runner.entered:
		if n != 1 {
			t.Fatalf("first entered run = %d, want 1", n)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("first runner did not start")
	}

	// Abandon the first apply; its runner goroutine is still blocked
	// unwinding. A second apply must not overlap it.
	app, _ = press(t, app, tea.KeyPressMsg{Code: tea.KeyEsc})
	if app.Screen() != "stacks" {
		t.Fatalf("screen = %q, want stacks after Esc", app.Screen())
	}
	app = runCheck(t, app)
	_, cmd = press(t, app, tea.KeyPressMsg{Code: tea.KeyEnter})
	execBatch(cmd)
	select {
	case n := <-runner.entered:
		t.Fatalf("second run entered (%d) before the first unwound", n)
	case <-time.After(300 * time.Millisecond):
	}

	close(runner.release)
	select {
	case n := <-runner.entered:
		if n != 2 {
			t.Fatalf("second entered run = %d, want 2", n)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("second runner did not start after the first unwound")
	}
	if got := runner.maxSeen(); got != 1 {
		t.Errorf("max concurrent runs = %d, want 1", got)
	}
}
