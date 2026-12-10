package engine

import (
	"context"
	"fmt"
	"sync"

	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/manifest"
)

// Approval grants one-shot confirmations scoped to a verb, plane, and stack.
// A confirmation is consumed by the first successful ApproveVerb for that
// scope, so a single --yes or TUI confirm cannot authorize later runs.
type Approval struct {
	mu        sync.Mutex
	confirmed map[string]bool
	// Planes, when set, decides confirmation by endpoint: an
	// endpoint-less plane targets a real backend and always requires
	// confirmation, whatever its name. Unset falls back to the legacy
	// plane-name policy for tests.
	Planes map[string]manifest.PlaneConfig
}

func NewApproval() *Approval {
	return &Approval{confirmed: map[string]bool{}}
}

func approvalKey(verb, plane, stackName string) string {
	return verb + "\x00" + plane + "\x00" + stackName
}

// NeedsConfirmation reports the apply policy: a real (endpoint-less)
// plane, or the observability stack on any plane, requires confirmation
// to apply.
func (a *Approval) NeedsConfirmation(plane string, stack manifest.Stack) bool {
	if stack.IsObservability() {
		return true
	}
	if a.Planes != nil {
		p, ok := a.Planes[plane]
		return !ok || p.Endpoint == ""
	}
	return plane == "aws"
}

// RequiresConfirmation reports whether a verb needs confirmation for a stack.
// Destroy always requires it; recovery performs an apply to the
// observability stack and always requires it; apply follows
// NeedsConfirmation; plan never does.
func (a *Approval) RequiresConfirmation(verb, plane string, stack manifest.Stack) bool {
	switch verb {
	case "destroy", "recover", "drop-seeder":
		return true
	case "apply":
		return a.NeedsConfirmation(plane, stack)
	default:
		return false
	}
}

func (a *Approval) Approve(ctx context.Context, plane string, stack manifest.Stack) error {
	return a.ApproveVerb(ctx, "apply", plane, stack)
}

func (a *Approval) ApproveVerb(ctx context.Context, verb, plane string, stack manifest.Stack) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if !a.RequiresConfirmation(verb, plane, stack) {
		return nil
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	key := approvalKey(verb, plane, stack.Name)
	if a.confirmed == nil || !a.confirmed[key] {
		return fmt.Errorf("%s on plane %q for stack %q requires confirmation", verb, plane, stack.Name)
	}
	delete(a.confirmed, key)
	return nil
}

// ConfirmFor grants a one-shot confirmation for each named stack.
func (a *Approval) ConfirmFor(verb, plane string, stacks []manifest.Stack) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.confirmed == nil {
		a.confirmed = map[string]bool{}
	}
	for _, stack := range stacks {
		a.confirmed[approvalKey(verb, plane, stack.Name)] = true
	}
}
