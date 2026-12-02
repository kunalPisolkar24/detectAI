package engine

import (
	"context"
	"fmt"
	"slices"

	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/carrier"
	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/component"
	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/driver"
	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/inject"
	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/manifest"
	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/values"
)

type Runner struct {
	Manifest    *manifest.Manifest
	Resolver    *values.Resolver
	Driver      driver.Driver
	Compose     driver.ComponentDriver
	Credentials carrier.Credentials
	Graph       *component.Graph
}

type Result struct {
	Component string
	Stack     string
	Status    string
	Driver    driver.Result
	Err       error
}

type work struct {
	component manifest.Component
	aliases   []string
}

func (r *Runner) Run(
	ctx context.Context,
	components []manifest.Component,
	plane, verb, account string,
) ([]Result, error) {
	if verb != "plan" && verb != "apply" && verb != "destroy" {
		return nil, fmt.Errorf("unknown verb %q", verb)
	}
	graph := r.Graph
	if graph == nil {
		graph = component.New(r.Manifest)
	}
	ids := make([]string, 0, len(components))
	for _, item := range components {
		ids = append(ids, item.ID)
	}
	ordered, err := graph.Order(ids)
	if err != nil {
		return nil, err
	}
	if verb == "destroy" {
		ordered = component.Reverse(ordered)
	}

	results := make([]Result, 0, len(ordered))
	for _, item := range groupWork(ordered, plane) {
		result := r.runWork(ctx, item.component, plane, verb, account)
		results = append(results, result)
		for _, alias := range item.aliases {
			copy := result
			copy.Component = alias
			results = append(results, copy)
		}
		if result.Status == "failed" {
			return results, nil
		}
	}
	return results, nil
}

func groupWork(ordered []manifest.Component, plane string) []work {
	groups := make([]work, 0, len(ordered))
	byKey := map[string]int{}
	for _, item := range ordered {
		if len(item.Planes) > 0 && !slices.Contains(item.Planes, plane) {
			groups = append(groups, work{component: item})
			continue
		}
		key := item.Stack
		if plane == "dev" && item.Compose != "" {
			key = item.ID
		}
		if index, ok := byKey[key]; ok {
			groups[index].aliases = append(groups[index].aliases, item.ID)
			continue
		}
		byKey[key] = len(groups)
		groups = append(groups, work{component: item})
	}
	return groups
}

func (r *Runner) runWork(
	ctx context.Context,
	item manifest.Component,
	plane, verb, account string,
) Result {
	result := Result{Component: item.ID}
	if len(item.Planes) > 0 && !slices.Contains(item.Planes, plane) {
		result.Status = "skipped"
		result.Err = fmt.Errorf("component %q is not supported on plane %q yet", item.ID, plane)
		return result
	}

	stack, ok := r.stackNamed(item.Stack)
	if !ok {
		result.Status = "failed"
		result.Err = fmt.Errorf("component %q references unknown stack %q", item.ID, item.Stack)
		return result
	}
	result.Stack = stack.Name

	loaded, err := r.Resolver.Resolve(ctx, stack, values.LoadContext{Root: r.Manifest.Dir, Plane: plane})
	if err != nil {
		result.Status = "skipped"
		result.Err = err
		return result
	}
	if errs := values.ValidateValues(loaded, r.Manifest.RulesForStack(stack.Name)); len(errs) > 0 {
		result.Status = "skipped"
		result.Err = &errs
		return result
	}
	built, err := inject.Build(r.Manifest, stack, loaded, plane, account)
	if err != nil {
		result.Status = "failed"
		result.Err = err
		return result
	}
	overlay, err := r.Credentials.For(ctx, plane, stack)
	if err != nil {
		result.Status = "failed"
		result.Err = err
		return result
	}
	for key, value := range overlay {
		built.Env[key] = value
	}

	executed, err := r.execute(ctx, item, stack, plane, verb, built.Env, built.Backend)
	result.Driver = executed
	if err != nil {
		result.Status = "failed"
		result.Err = err
		return result
	}
	if executed.ExitCode != 0 {
		result.Status = "failed"
		result.Err = fmt.Errorf("command exited %d", executed.ExitCode)
		return result
	}
	result.Status = statusFor(verb)
	return result
}

func (r *Runner) execute(
	ctx context.Context,
	item manifest.Component,
	stack manifest.Stack,
	plane, verb string,
	env map[string]string,
	backend driver.Backend,
) (driver.Result, error) {
	if plane == "dev" && item.Compose != "" {
		return r.runCompose(ctx, item, verb, env)
	}
	switch verb {
	case "plan":
		return r.Driver.Plan(ctx, stack, backend, env)
	case "apply":
		return r.Driver.Apply(ctx, stack, backend, env)
	default:
		return r.Driver.Destroy(ctx, stack, backend, env)
	}
}

func (r *Runner) runCompose(ctx context.Context, item manifest.Component, verb string, env map[string]string) (driver.Result, error) {
	switch verb {
	case "plan":
		return r.Compose.Plan(ctx, item, env)
	case "apply":
		return r.Compose.Apply(ctx, item, env)
	default:
		return r.Compose.Destroy(ctx, item, env)
	}
}

func (r *Runner) stackNamed(name string) (manifest.Stack, bool) {
	for _, stack := range r.Manifest.Stacks {
		if stack.Name == name {
			return stack, true
		}
	}
	return manifest.Stack{}, false
}

func statusFor(verb string) string {
	switch verb {
	case "plan":
		return "planned"
	case "apply":
		return "applied"
	default:
		return "destroyed"
	}
}
