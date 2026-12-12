package manifest

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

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
	absolutize := func(root string) string {
		if root != "" && !filepath.IsAbs(root) {
			return filepath.Join(m.Dir, root)
		}
		return root
	}
	for i := range m.Stacks {
		m.Stacks[i].TerraformRoot = absolutize(m.Stacks[i].TerraformRoot)
	}
	for i := range m.Layers {
		for j := range m.Layers[i].Stacks {
			m.Layers[i].Stacks[j].TerraformRoot = absolutize(m.Layers[i].Stacks[j].TerraformRoot)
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
	var extra yaml.Node
	if err := decoder.Decode(&extra); err != io.EOF {
		if err == nil {
			return nil, fmt.Errorf("multiple YAML documents: only the first document is the manifest")
		}
		return nil, err
	}
	flatten(&m)
	return &m, nil
}

func flatten(m *Manifest) {
	expand := func(value string) string {
		return strings.ReplaceAll(value, "${project}", m.Project)
	}
	for _, layer := range m.Layers {
		for i := range layer.Stacks {
			stack := &layer.Stacks[i]
			rules := append([]InjectRule{}, m.Defaults.Inject...)
			rules = append(rules, layer.Defaults.Inject...)
			stack.Inject = append(rules, stack.Inject...)
			stack.RecoveryWindow = layer.Defaults.RecoveryWindow
			stack.SeederRole = expand(stack.SeederRole)
			m.Stacks = append(m.Stacks, *stack)
		}
		for i := range layer.Components {
			component := &layer.Components[i]
			component.Layer = layer.Name
			component.Planes = append([]string{}, layer.Planes...)
			for j := range component.Resources {
				component.Resources[j].Name = expand(component.Resources[j].Name)
			}
			for j := range component.Consumes {
				component.Consumes[j].Item = expand(component.Consumes[j].Item)
			}
			m.Components = append(m.Components, *component)
		}
	}
}
