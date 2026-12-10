package tui

import (
	"context"

	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/engine"
	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/manifest"
	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/secretsverify"
)

type Runner interface {
	Run(ctx context.Context, components []manifest.Component, plane, verb, account string, opts ...engine.RunOptions) ([]engine.Result, error)
}

type Carrier interface {
	Check(ctx context.Context, stacks []manifest.Stack, plane string) (account, serial string, needsToken bool, err error)
	Prepare(ctx context.Context, stacks []manifest.Stack, plane, account, serial, token string) error
	PrepareSessionOnly(ctx context.Context, stacks []manifest.Stack, plane, account, serial, token string) error
	Clear(ctx context.Context, stacks []manifest.Stack, plane, account string) ([]string, error)
	Refresh(ctx context.Context, stacks []manifest.Stack, plane, account, serial, token string) ([]string, error)
}

type State interface {
	StateStatus(ctx context.Context, plane, account string, stacks []manifest.Stack) ([]engine.StackState, error)
	BackupState(ctx context.Context, plane, account, stackName string) ([]string, error)
	RestoreState(ctx context.Context, plane, account, stackName, path string, force bool) ([]string, error)
	RecoverState(ctx context.Context, plane, account, stackName string) ([]string, error)
	VerifyReports(ctx context.Context, plane, account, stackName string) ([]secretsverify.Row, []string, error)
}

type Preflight interface {
	Check(ctx context.Context, stacks []manifest.Stack, plane, account string) ([]string, error)
}

type Approval interface {
	NeedsConfirmation(plane string, stack manifest.Stack) bool
	ConfirmFor(verb, plane string, stacks []manifest.Stack)
}
