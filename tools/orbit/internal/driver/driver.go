package driver

import (
	"context"

	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/manifest"
)

type Backend struct {
	Bucket   string
	Key      string
	Region   string
	Endpoint string
}

type Result struct {
	Stdout   string
	Stderr   string
	ExitCode int
}

type Runner interface {
	Run(ctx context.Context, name string, args []string, env map[string]string) (Result, error)
}

type Driver interface {
	Plan(ctx context.Context, stack manifest.Stack, backend Backend, env map[string]string) (Result, error)
	Apply(ctx context.Context, stack manifest.Stack, backend Backend, env map[string]string) (Result, error)
	Destroy(ctx context.Context, stack manifest.Stack, backend Backend, env map[string]string) (Result, error)
}
