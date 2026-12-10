package driver

import (
	"context"
	"strings"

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
	// Truncated reports captured output hit the size cap and was cut.
	// Callers that parse stdout (e.g. the plan guard) must not trust a
	// truncated result as complete evidence.
	Truncated bool
}

func StderrTail(s string) string {
	var lines []string
	for line := range strings.SplitSeq(s, "\n") {
		if trimmed := strings.TrimSpace(line); trimmed != "" {
			lines = append(lines, trimmed)
		}
	}
	if len(lines) > 2 {
		lines = lines[len(lines)-2:]
	}
	return strings.Join(lines, " ")
}

type Options struct {
	Backend Backend
	Env     map[string]string
	Targets []string
	// PlanOut, when set, makes Plan save the plan to this file and Apply
	// apply that exact saved plan instead of re-planning.
	PlanOut string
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
