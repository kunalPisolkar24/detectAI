package engine

import (
	"context"
	"fmt"

	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/manifest"
)

type FlociAutoApprove struct{}

func (FlociAutoApprove) Approve(_ context.Context, plane string, _ manifest.Stack) error {
	if plane == "floci" {
		return nil
	}
	return fmt.Errorf("apply on plane %q requires confirmation (TUI approval step not wired yet)", plane)
}
