package driver

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/manifest"
	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/plan"
)

type ComponentOptions struct {
	Services      []string
	ForceRecreate bool
	OnOutput      OutputFunc
}

type ComponentDriver interface {
	Apply(ctx context.Context, component manifest.Component, env map[string]string, opts ComponentOptions) (Result, error)
	Destroy(ctx context.Context, component manifest.Component, env map[string]string) (Result, error)
	Inspect(ctx context.Context, component manifest.Component, env map[string]string) (plan.Snapshot, error)
}

type ComposeDriver struct {
	Runner Runner
	Dir    string
}

func (d ComposeDriver) Apply(ctx context.Context, component manifest.Component, env map[string]string, opts ComponentOptions) (Result, error) {
	args := []string{"up", "-d"}
	if opts.ForceRecreate {
		args = append(args, "--force-recreate")
	}
	args = append(args, opts.Services...)
	if opts.OnOutput != nil {
		if runner, ok := d.Runner.(StreamingRunner); ok {
			return d.runStreaming(ctx, runner, component, env, opts.OnOutput, args...)
		}
	}
	return d.run(ctx, component, env, args...)
}

func (d ComposeDriver) Destroy(ctx context.Context, component manifest.Component, env map[string]string) (Result, error) {
	return d.run(ctx, component, env, "down", "--remove-orphans")
}

const configHashLabel = `{{index .Config.Labels "com.docker.compose.config-hash"}}`

func (d ComposeDriver) Inspect(ctx context.Context, component manifest.Component, env map[string]string) (plan.Snapshot, error) {
	path, err := d.pathFor(component)
	if err != nil {
		return plan.Snapshot{}, err
	}
	services, err := d.desiredServices(ctx, path, env)
	if err != nil {
		return plan.Snapshot{}, err
	}
	actual, err := d.actualServices(ctx, path, env)
	if err != nil {
		return plan.Snapshot{}, err
	}
	return plan.Snapshot{Services: services, Actual: actual}, nil
}

func (d ComposeDriver) desiredServices(ctx context.Context, path string, env map[string]string) ([]plan.Service, error) {
	list, err := d.Runner.Run(ctx, "docker", []string{"compose", "-f", path, "config", "--services"}, env)
	if err != nil {
		return nil, err
	}
	if err := checkCall("compose config", list); err != nil {
		return nil, err
	}
	services := make([]plan.Service, 0)
	for _, name := range strings.Fields(list.Stdout) {
		call, err := d.Runner.Run(ctx, "docker", []string{"compose", "-f", path, "config", "--hash", name}, env)
		if err != nil {
			return nil, err
		}
		if err := checkCall("compose config --hash "+name, call); err != nil {
			return nil, err
		}
		fields := strings.Fields(call.Stdout)
		if len(fields) != 2 {
			return nil, fmt.Errorf("unexpected hash output for %s: %q", name, call.Stdout)
		}
		services = append(services, plan.Service{Name: name, Hash: fields[1]})
	}
	return services, nil
}

func (d ComposeDriver) actualServices(ctx context.Context, path string, env map[string]string) ([]plan.ServiceState, error) {
	list, err := d.Runner.Run(ctx, "docker", []string{"compose", "-f", path, "ps", "--all", "--format", "json"}, env)
	if err != nil {
		return nil, err
	}
	if err := checkCall("compose ps", list); err != nil {
		return nil, err
	}
	states := make([]plan.ServiceState, 0)
	for line := range strings.SplitSeq(strings.TrimSpace(list.Stdout), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		var container struct {
			ID      string `json:"ID"`
			Service string `json:"Service"`
			State   string `json:"State"`
			Health  string `json:"Health"`
		}
		if err := json.Unmarshal([]byte(line), &container); err != nil {
			return nil, fmt.Errorf("parse compose ps output %q: %w", line, err)
		}
		if container.Service == "" || container.ID == "" {
			return nil, fmt.Errorf("parse compose ps output %q: container has no service or ID", line)
		}
		hash, err := d.containerHash(ctx, container.ID, env)
		if err != nil {
			return nil, err
		}
		states = append(states, plan.ServiceState{
			Service: container.Service,
			State:   container.State,
			Health:  container.Health,
			Hash:    hash,
		})
	}
	return states, nil
}

func (d ComposeDriver) containerHash(ctx context.Context, id string, env map[string]string) (string, error) {
	call, err := d.Runner.Run(ctx, "docker", []string{"inspect", "--format", configHashLabel, id}, env)
	if err != nil {
		return "", err
	}
	if err := checkCall("docker inspect "+id, call); err != nil {
		return "", err
	}
	return strings.TrimSpace(call.Stdout), nil
}

func checkCall(name string, result Result) error {
	if result.ExitCode != 0 {
		return fmt.Errorf("%s exited %d: %s", name, result.ExitCode, strings.TrimSpace(result.Stderr))
	}
	return nil
}

func (d ComposeDriver) pathFor(component manifest.Component) (string, error) {
	if component.Compose == "" {
		return "", fmt.Errorf("component %q has no compose file", component.ID)
	}
	if d.Dir == "" {
		return component.Compose, nil
	}
	return filepath.Join(d.Dir, component.Compose), nil
}

func (d ComposeDriver) run(ctx context.Context, component manifest.Component, env map[string]string, args ...string) (Result, error) {
	path, err := d.pathFor(component)
	if err != nil {
		return Result{}, err
	}
	call := append([]string{"compose", "-f", path}, args...)
	return d.Runner.Run(ctx, "docker", call, env)
}

func (d ComposeDriver) runStreaming(ctx context.Context, runner StreamingRunner, component manifest.Component, env map[string]string, onLine OutputFunc, args ...string) (Result, error) {
	path, err := d.pathFor(component)
	if err != nil {
		return Result{}, err
	}
	call := append([]string{"compose", "-f", path}, args...)
	return runner.RunStreaming(ctx, "docker", call, env, onLine)
}
