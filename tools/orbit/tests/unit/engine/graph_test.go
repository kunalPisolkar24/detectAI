package engine_test

import (
	"strings"
	"testing"

	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/engine"
	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/manifest"
)

func TestOrderUsesDependsOnAndConsumes(t *testing.T) {
	stacks := []manifest.Stack{
		{Name: "webhook", DependsOn: []string{"infra"}},
		{Name: "api", Consumes: []manifest.Binding{{Stack: "infra"}}},
		{Name: "infra"},
	}
	ordered, err := engine.Order(stacks)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"infra", "api", "webhook"}
	for i, name := range want {
		if ordered[i].Name != name {
			t.Errorf("order = %v, want %v", calledNames(ordered), want)
		}
	}
}

func calledNames(stacks []manifest.Stack) []string {
	names := make([]string, 0, len(stacks))
	for _, stack := range stacks {
		names = append(names, stack.Name)
	}
	return names
}

func TestOrderRejectsCycle(t *testing.T) {
	stacks := []manifest.Stack{
		{Name: "a", DependsOn: []string{"b"}},
		{Name: "b", DependsOn: []string{"a"}},
	}
	_, err := engine.Order(stacks)
	if err == nil || !strings.Contains(err.Error(), "cycle") {
		t.Errorf("error = %v, want a cycle error", err)
	}
}

func TestOrderIgnoresDependenciesOutsideSelection(t *testing.T) {
	stacks := []manifest.Stack{{Name: "api", DependsOn: []string{"infra"}}}
	ordered, err := engine.Order(stacks)
	if err != nil {
		t.Fatal(err)
	}
	if len(ordered) != 1 || ordered[0].Name != "api" {
		t.Errorf("order = %v", calledNames(ordered))
	}
}

func TestReverse(t *testing.T) {
	stacks := []manifest.Stack{{Name: "a"}, {Name: "b"}, {Name: "c"}}
	reversed := engine.Reverse(stacks)
	want := []string{"c", "b", "a"}
	for i, name := range want {
		if reversed[i].Name != name {
			t.Errorf("reverse = %v, want %v", calledNames(reversed), want)
		}
	}
}
