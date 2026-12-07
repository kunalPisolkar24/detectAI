package engine

import (
	"context"
	"fmt"

	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/manifest"
)

type Approval struct {
	confirmed bool
}

func NewApproval() *Approval {
	return &Approval{}
}

func (a *Approval) Approve(_ context.Context, plane string, stack manifest.Stack) error {
	if a.NeedsConfirmation(plane, stack) && !a.confirmed {
		return fmt.Errorf("apply on plane %q for stack %q requires confirmation", plane, stack.Name)
	}
	return nil
}

func (a *Approval) NeedsConfirmation(plane string, stack manifest.Stack) bool {
	return plane == "aws" || stack.Slug == "observability"
}

func (a *Approval) Confirm() {
	a.confirmed = true
}
