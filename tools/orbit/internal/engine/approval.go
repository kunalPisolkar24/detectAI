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
}

func NewApproval() *Approval {
	return &Approval{confirmed: map[string]bool{}}
}

func approvalKey(verb, plane, stackName string) string {
	return verb + "\x00" + plane + "\x00" + stackName
}

// NeedsConfirmation reports the apply policy: the aws plane, or the
// observability stack on any plane, requires confirmation to apply.
func (a *Approval) NeedsConfirmation(plane string, stack manifest.Stack) bool {
	return plane == "aws" || stack.Slug == "observability"
}

// RequiresConfirmation reports whether a verb needs confirmation for a stack.
// Destroy always requires it; recovery performs an apply to the
// observability stack and always requires it; apply follows
// NeedsConfirmation; plan never does.
func (a *Approval) RequiresConfirmation(verb, plane string, stack manifest.Stack) bool {
	switch verb {
	case "destroy", "recover":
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

func (a *Approval) ApproveVerb(_ context.Context, verb, plane string, stack manifest.Stack) error {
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
