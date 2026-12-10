package component

import (
	"fmt"
	"maps"
	"slices"

	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/manifest"
)

var layerRank = map[string]int{"infra": 0, "secrets": 1, "deployment": 2, "observability": 3}

func LayerRank(layer string) int {
	return layerRank[layer]
}

type Graph struct {
	components map[string]manifest.Component
	err        error
}

func New(m *manifest.Manifest) *Graph {
	g := &Graph{components: map[string]manifest.Component{}}
	if m == nil {
		g.err = fmt.Errorf("component graph built from a nil manifest")
		return g
	}
	for _, component := range m.Components {
		if _, dup := g.components[component.ID]; dup && g.err == nil {
			g.err = fmt.Errorf("duplicate component id %q", component.ID)
			continue
		}
		g.components[component.ID] = component
	}
	return g
}

func (g *Graph) Dependencies(component manifest.Component) []string {
	if component.Layer != "deployment" {
		return nil
	}
	deps := map[string]bool{}
	for _, id := range component.DependsOn {
		deps[id] = true
	}
	for _, binding := range component.Consumes {
		for _, provider := range g.components {
			if slices.Contains(provider.Provides, binding.Output) {
				deps[provider.ID] = true
			}
		}
	}
	delete(deps, component.ID)
	return slices.Sorted(maps.Keys(deps))
}

// Expand returns the transitive dependency closure of ids within the
// selected set. Unknown ids are ignored (Order reports them as errors);
// callers that must reject unknowns should validate with Order first.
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
	if g.err != nil {
		return nil, g.err
	}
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
			// Dependencies outside the selected set are intentionally
			// not pulled in: Order arranges the requested subset (e.g.
			// a targeted apply), it does not expand the selection.
			// Use Expand first when full closure is wanted.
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
	// Visit roots in layer-rank order for determinism, but never re-sort
	// the topological result: a post-sort by rank can invert a real
	// depends_on edge (a low-rank component depending on a high-rank one).
	roots := slices.Sorted(maps.Keys(selected))
	slices.SortStableFunc(roots, func(a, b string) int {
		return layerRank[g.components[a].Layer] - layerRank[g.components[b].Layer]
	})
	for _, id := range roots {
		if err := visit(id); err != nil {
			return nil, err
		}
	}
	return ordered, nil
}

func Reverse(components []manifest.Component) []manifest.Component {
	reversed := make([]manifest.Component, 0, len(components))
	for _, component := range slices.Backward(components) {
		reversed = append(reversed, component)
	}
	return reversed
}
