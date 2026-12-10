package values

import (
	"context"
	"fmt"

	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/manifest"
	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/outputs"
)

type BindingSource struct {
	Manifest *manifest.Manifest
	Provider outputs.Provider
}

func (b BindingSource) Load(ctx context.Context, stack manifest.Stack, lc LoadContext) (Values, error) {
	// Dev services read env_file and compose defaults; no Terraform outputs exist on that plane.
	if lc.Plane == "dev" {
		return Values{}, nil
	}
	resolved := Values{}
	for _, binding := range b.Manifest.BindingsForStack(stack.Name) {
		value, found, err := b.Provider.Lookup(ctx, lc.Plane, lc.Account, binding.Stack, binding.Output, binding.Item)
		if err != nil {
			return nil, fmt.Errorf("binding %s: %w", binding.Key, err)
		}
		if !found || value == "" {
			if binding.Optional {
				envValues, envErr := EnvFileSource{}.Load(ctx, stack, lc)
				if envErr == nil && envValues[binding.Key] != "" {
					resolved[binding.Key] = envValues[binding.Key]
					continue
				}
				detail := ""
				if envErr != nil {
					detail = fmt.Sprintf(" (env file: %v)", envErr)
				}
				return nil, fmt.Errorf(
					"binding %s: output %s.%s from %s is unavailable and no value is set in the env file%s — apply %s first or set %s in the env file",
					binding.Key, binding.Output, binding.Item, binding.Stack, detail, binding.Stack, binding.Key,
				)
			}
			return nil, fmt.Errorf(
				"binding %s: output %s.%s from %s is unavailable — apply %s first",
				binding.Key, binding.Output, binding.Item, binding.Stack, binding.Stack,
			)
		}
		resolved[binding.Key] = value
	}
	return resolved, nil
}
