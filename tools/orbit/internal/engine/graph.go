package engine

import (
	"fmt"
	"maps"
	"slices"

	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/manifest"
)

func Order(stacks []manifest.Stack) ([]manifest.Stack, error) {
	byName := make(map[string]manifest.Stack, len(stacks))
	for _, stack := range stacks {
		byName[stack.Name] = stack
	}

	ordered := make([]manifest.Stack, 0, len(stacks))
	visiting := map[string]bool{}
	visited := map[string]bool{}

	var visit func(string) error
	visit = func(name string) error {
		if visited[name] {
			return nil
		}
		if visiting[name] {
			return fmt.Errorf("dependency cycle at %q", name)
		}
		visiting[name] = true
		stack, ok := byName[name]
		if !ok {
			return fmt.Errorf("dependency %q is not in the selected set", name)
		}
		for _, dependency := range dependencies(stack) {
			if _, selected := byName[dependency]; !selected {
				continue
			}
			if err := visit(dependency); err != nil {
				return err
			}
		}
		visiting[name] = false
		visited[name] = true
		ordered = append(ordered, stack)
		return nil
	}

	for _, name := range slices.Sorted(maps.Keys(byName)) {
		if err := visit(name); err != nil {
			return nil, err
		}
	}
	return ordered, nil
}

func Reverse(stacks []manifest.Stack) []manifest.Stack {
	reversed := make([]manifest.Stack, 0, len(stacks))
	for i := len(stacks) - 1; i >= 0; i-- {
		reversed = append(reversed, stacks[i])
	}
	return reversed
}

func dependencies(stack manifest.Stack) []string {
	deps := append([]string{}, stack.DependsOn...)
	for _, binding := range stack.Consumes {
		deps = append(deps, binding.Stack)
	}
	return deps
}
