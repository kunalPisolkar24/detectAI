package tui

import (
	"context"

	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/engine"
	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/manifest"
)

type Runner interface {
	Run(ctx context.Context, stacks []manifest.Stack, plane, verb, account string) ([]engine.Result, error)
}

type AccountResolver interface {
	Resolve(ctx context.Context, plane string) (string, error)
}
