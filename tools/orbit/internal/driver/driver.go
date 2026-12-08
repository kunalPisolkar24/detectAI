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

type Options struct {
	Backend Backend
	Env     map[string]string
	Targets []string
}

type Runner interface {
	Run(ctx context.Context, name string, args []string, env map[string]string) (Result, error)
}

type OutputFunc func(line string)

type StreamingRunner interface {
	Runner
	RunStreaming(ctx context.Context, name string, args []string, env map[string]string, onLine OutputFunc) (Result, error)
}

type Driver interface {
	Plan(ctx context.Context, stack manifest.Stack, opts Options) (Result, error)
	Apply(ctx context.Context, stack manifest.Stack, opts Options) (Result, error)
	Destroy(ctx context.Context, stack manifest.Stack, opts Options) (Result, error)
}
