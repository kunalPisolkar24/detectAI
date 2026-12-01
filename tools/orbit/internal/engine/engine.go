package engine

import (
	"context"
	"fmt"

	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/carrier"
	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/driver"
	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/inject"
	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/manifest"
	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/values"
)

type Runner struct {
	Manifest    *manifest.Manifest
	Resolver    *values.Resolver
	Driver      driver.Driver
	Credentials carrier.Credentials
}

type Result struct {
	Stack  string
	Status string
	Driver driver.Result
	Err    error
}

func (r *Runner) Run(
	ctx context.Context,
	stacks []manifest.Stack,
	plane, verb, account string,
) ([]Result, error) {
	if verb != "plan" && verb != "apply" && verb != "destroy" {
		return nil, fmt.Errorf("unknown verb %q", verb)
	}
	ordered, err := Order(stacks)
	if err != nil {
		return nil, err
	}
	if verb == "destroy" {
		ordered = Reverse(ordered)
	}

	results := make([]Result, 0, len(ordered))
	for _, stack := range ordered {
		result := r.runStack(ctx, stack, plane, verb, account)
		results = append(results, result)
		if result.Status == "failed" {
			return results, nil
		}
	}
	return results, nil
}

func (r *Runner) runStack(
	ctx context.Context,
	stack manifest.Stack,
	plane, verb, account string,
) Result {
	result := Result{Stack: stack.Name}

	loaded, err := r.Resolver.Resolve(ctx, stack, values.LoadContext{Root: r.Manifest.Dir, Plane: plane})
	if err != nil {
		result.Status = "skipped"
		result.Err = err
		return result
	}
	if errs := values.ValidateValues(stack, loaded); len(errs) > 0 {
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

	var executed driver.Result
	switch verb {
	case "plan":
		executed, err = r.Driver.Plan(ctx, stack, built.Backend, built.Env)
	case "apply":
		executed, err = r.Driver.Apply(ctx, stack, built.Backend, built.Env)
	case "destroy":
		executed, err = r.Driver.Destroy(ctx, stack, built.Backend, built.Env)
	}
	result.Driver = executed
	if err != nil {
		result.Status = "failed"
		result.Err = err
		return result
	}
	if executed.ExitCode != 0 {
		result.Status = "failed"
		result.Err = fmt.Errorf("terraform exited %d", executed.ExitCode)
		return result
	}
	result.Status = statusFor(verb)
	return result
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
