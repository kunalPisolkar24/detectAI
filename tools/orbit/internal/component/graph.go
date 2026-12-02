package component

import (
	"fmt"
	"maps"
	"slices"

	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/manifest"
)

var layerRank = map[string]int{"infra": 0, "secrets": 1, "deployment": 2, "observability": 3}

type Graph struct {
	components map[string]manifest.Component
	stacks     map[string]manifest.Stack
}

func New(m *manifest.Manifest) *Graph {
	components := make(map[string]manifest.Component, len(m.Components))
	for _, component := range m.Components {
		components[component.ID] = component
	}
	stacks := make(map[string]manifest.Stack, len(m.Stacks))
	for _, stack := range m.Stacks {
		stacks[stack.Name] = stack
	}
	return &Graph{components: components, stacks: stacks}
}

func (g *Graph) Dependencies(component manifest.Component) []string {
	if component.Layer != "deployment" {
		return nil
	}
	deps := map[string]bool{}
	for _, id := range component.DependsOn {
		deps[id] = true
	}
	if stack, ok := g.stacks[component.Stack]; ok {
		for _, binding := range stack.Consumes {
			for _, provider := range g.components {
				if slices.Contains(provider.Provides, binding.Output) {
					deps[provider.ID] = true
				}
			}
		}
	}
	delete(deps, component.ID)
	return slices.Sorted(maps.Keys(deps))
}

func (g *Graph) Expand(ids []string) []string {
	seen := map[string]bool{}
	var visit func(string)
	visit = func(id string) {
		if seen[id] {
			return
		}
		component, ok := g.components[id]
		if !ok {
			return
		}
		seen[id] = true
		for _, dependency := range g.Dependencies(component) {
			visit(dependency)
		}
	}
	for _, id := range ids {
		visit(id)
	}
	return slices.Sorted(maps.Keys(seen))
}

func (g *Graph) Order(ids []string) ([]manifest.Component, error) {
	ordered, err := g.orderIDs(ids)
	if err != nil {
		return nil, err
	}
	components := make([]manifest.Component, 0, len(ordered))
	for _, id := range ordered {
		components = append(components, g.components[id])
	}
	return components, nil
}

func (g *Graph) orderIDs(ids []string) ([]string, error) {
	selected := map[string]bool{}
	for _, id := range ids {
		if _, ok := g.components[id]; !ok {
			return nil, fmt.Errorf("unknown component %q", id)
		}
		selected[id] = true
	}

	visiting := map[string]bool{}
	visited := map[string]bool{}
	ordered := []string{}
	var visit func(string) error
	visit = func(id string) error {
		if visited[id] {
			return nil
		}
		if visiting[id] {
			return fmt.Errorf("dependency cycle at component %q", id)
		}
		visiting[id] = true
		for _, dependency := range g.Dependencies(g.components[id]) {
			if !selected[dependency] {
				continue
			}
			if err := visit(dependency); err != nil {
				return err
			}
		}
		visiting[id] = false
		visited[id] = true
		ordered = append(ordered, id)
		return nil
	}
	for _, id := range slices.Sorted(maps.Keys(selected)) {
		if err := visit(id); err != nil {
			return nil, err
		}
	}

	slices.SortStableFunc(ordered, func(a, b string) int {
		return layerRank[g.components[a].Layer] - layerRank[g.components[b].Layer]
	})
	return ordered, nil
}

func Reverse(components []manifest.Component) []manifest.Component {
	reversed := make([]manifest.Component, 0, len(components))
	for i := len(components) - 1; i >= 0; i-- {
		reversed = append(reversed, components[i])
	}
	return reversed
}
