package manifest

import (
	"fmt"
	"io"
	"os"
	"path/filepath"

	"go.yaml.in/yaml/v3"
)

func Load(path string) (*Manifest, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("cannot read %s: %w", path, err)
	}
	defer file.Close()

	m, err := decode(file)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if errs := Validate(m); len(errs) > 0 {
		return nil, &errs
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("resolve %s: %w", path, err)
	}
	m.Dir = filepath.Dir(abs)
	for i := range m.Stacks {
		if root := m.Stacks[i].TerraformRoot; root != "" && !filepath.IsAbs(root) {
			m.Stacks[i].TerraformRoot = filepath.Join(m.Dir, root)
		}
	}
	return m, nil
}

func decode(r io.Reader) (*Manifest, error) {
	var m Manifest
	decoder := yaml.NewDecoder(r)
	decoder.KnownFields(true)
	if err := decoder.Decode(&m); err != nil {
		return nil, err
	}
	flatten(&m)
	return &m, nil
}

func flatten(m *Manifest) {
	for _, layer := range m.Layers {
		for i := range layer.Stacks {
			stack := &layer.Stacks[i]
			rules := append([]InjectRule{}, m.Defaults.Inject...)
			rules = append(rules, layer.Defaults.Inject...)
			stack.Inject = append(rules, stack.Inject...)
			stack.RecoveryWindow = layer.Defaults.RecoveryWindow
			m.Stacks = append(m.Stacks, *stack)
		}
		for i := range layer.Components {
			component := &layer.Components[i]
			component.Layer = layer.Name
			component.Planes = append([]string{}, layer.Planes...)
			m.Components = append(m.Components, *component)
		}
	}
}
