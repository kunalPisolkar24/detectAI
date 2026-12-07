package tui

import (
	"context"

	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/engine"
	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/manifest"
)

type Runner interface {
	Run(ctx context.Context, components []manifest.Component, plane, verb, account string) ([]engine.Result, error)
}

type Carrier interface {
	Check(ctx context.Context, stacks []manifest.Stack, plane string) (account, serial string, needsToken bool, err error)
	Prepare(ctx context.Context, stacks []manifest.Stack, plane, account, serial, token string) error
}

type Preflight interface {
	Check(ctx context.Context, stacks []manifest.Stack, plane string) ([]string, error)
}

type Approval interface {
	NeedsConfirmation(plane string, stack manifest.Stack) bool
	Confirm()
}
