package manifest

func (m *Manifest) StackNamed(name string) (Stack, bool) {
	for _, stack := range m.Stacks {
		if stack.Name == name {
			return stack, true
		}
	}
	return Stack{}, false
}

func (m *Manifest) ComponentNamed(id string) (Component, bool) {
	for _, component := range m.Components {
		if component.ID == id {
			return component, true
		}
	}
	return Component{}, false
}

func (m *Manifest) ResourcesForStack(name string) []Resource {
	var resources []Resource
	for _, component := range m.Components {
		if component.Stack != name {
			continue
		}
		resources = append(resources, component.Resources...)
	}
	return resources
}

func (m *Manifest) BindingsForStack(name string) []Binding {
	var bindings []Binding
	for _, component := range m.Components {
		if component.Stack != name {
			continue
		}
		bindings = append(bindings, component.Consumes...)
	}
	return bindings
}

func (m *Manifest) RulesForStack(name string) []Rule {
	var rules []Rule
	for _, component := range m.Components {
		if component.Stack != name {
			continue
		}
		rules = append(rules, component.Rules...)
	}
	return rules
}
