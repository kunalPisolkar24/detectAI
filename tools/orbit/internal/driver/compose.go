package driver

import (
	"context"
	"fmt"
	"path/filepath"

	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/manifest"
)

type ComponentDriver interface {
	Plan(ctx context.Context, component manifest.Component, env map[string]string) (Result, error)
	Apply(ctx context.Context, component manifest.Component, env map[string]string) (Result, error)
	Destroy(ctx context.Context, component manifest.Component, env map[string]string) (Result, error)
}

type ComposeDriver struct {
	Runner Runner
	Dir    string
}

func (d ComposeDriver) Plan(ctx context.Context, component manifest.Component, env map[string]string) (Result, error) {
	return d.run(ctx, component, env, "config")
}

func (d ComposeDriver) Apply(ctx context.Context, component manifest.Component, env map[string]string) (Result, error) {
	return d.run(ctx, component, env, "up", "-d")
}

func (d ComposeDriver) Destroy(ctx context.Context, component manifest.Component, env map[string]string) (Result, error) {
	return d.run(ctx, component, env, "down")
}

func (d ComposeDriver) run(ctx context.Context, component manifest.Component, env map[string]string, args ...string) (Result, error) {
	if component.Compose == "" {
		return Result{}, fmt.Errorf("component %q has no compose file", component.ID)
	}
	path := component.Compose
	if d.Dir != "" {
		path = filepath.Join(d.Dir, path)
	}
	call := append([]string{"compose", "-f", path}, args...)
	return d.Runner.Run(ctx, "docker", call, env)
}
