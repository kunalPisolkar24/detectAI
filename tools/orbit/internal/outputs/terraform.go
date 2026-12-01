package outputs

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/driver"
	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/manifest"
)

type Terraform struct {
	Manifest *manifest.Manifest
	Runner   driver.Runner
	Env      map[string]string

	cache map[string]map[string]map[string]string
}

type terraformOutput struct {
	Value map[string]string `json:"value"`
}

func (t *Terraform) Lookup(ctx context.Context, _ string, stack, output, item string) (string, bool, error) {
	all, err := t.outputs(ctx, stack)
	if err != nil {
		return "", false, err
	}
	values, ok := all[output]
	if !ok {
		return "", false, nil
	}
	value, ok := values[item]
	if !ok {
		return "", false, nil
	}
	return value, true, nil
}

func (t *Terraform) outputs(ctx context.Context, stack string) (map[string]map[string]string, error) {
	if cached, ok := t.cache[stack]; ok {
		return cached, nil
	}

	root, ok := t.rootFor(stack)
	if !ok {
		return nil, fmt.Errorf("stack %q is not in the catalog", stack)
	}
	if root == "" {
		return nil, fmt.Errorf("stack %q has no terraform root", stack)
	}

	result, err := t.Runner.Run(ctx, "terraform", []string{"-chdir=" + root, "output", "-json"}, t.Env)
	if err != nil {
		return nil, fmt.Errorf("read outputs for %s: %w", stack, err)
	}
	if result.ExitCode != 0 {
		return nil, fmt.Errorf("read outputs for %s: terraform exited %d: %s", stack, result.ExitCode, result.Stderr)
	}

	var decoded map[string]terraformOutput
	if err := json.Unmarshal([]byte(result.Stdout), &decoded); err != nil {
		return nil, fmt.Errorf("decode outputs for %s: %w", stack, err)
	}
	all := make(map[string]map[string]string, len(decoded))
	for name, value := range decoded {
		all[name] = value.Value
	}
	if t.cache == nil {
		t.cache = map[string]map[string]map[string]string{}
	}
	t.cache[stack] = all
	return all, nil
}

func (t *Terraform) rootFor(name string) (string, bool) {
	for _, stack := range t.Manifest.Stacks {
		if stack.Name == name {
			return stack.TerraformRoot, true
		}
	}
	return "", false
}
