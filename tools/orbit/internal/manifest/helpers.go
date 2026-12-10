package manifest

import "fmt"

// ResourceKeys extracts the declared keys of a values-shaped resource,
// split into required keys (declared and not in optional_keys) and
// optional keys. Malformed attributes are an error, never silently dropped.
func ResourceKeys(resource Resource) (required, optional []string, err error) {
	keys, err := stringAttributeList(resource, "keys")
	if err != nil {
		return nil, nil, err
	}
	optionalKeys, err := stringAttributeList(resource, "optional_keys")
	if err != nil {
		return nil, nil, err
	}
	optionalSet := map[string]bool{}
	for _, key := range optionalKeys {
		if optionalSet[key] {
			return nil, nil, fmt.Errorf("%s resource %q: duplicate optional key %q", resource.Type, resource.Name, key)
		}
		optionalSet[key] = true
	}
	keySet := map[string]bool{}
	for _, key := range keys {
		if keySet[key] {
			return nil, nil, fmt.Errorf("%s resource %q: duplicate key %q", resource.Type, resource.Name, key)
		}
		keySet[key] = true
	}
	for key := range optionalSet {
		if !keySet[key] {
			return nil, nil, fmt.Errorf("%s resource %q: optional key %q is not declared in keys", resource.Type, resource.Name, key)
		}
	}
	for _, key := range keys {
		if optionalSet[key] {
			optional = append(optional, key)
		} else {
			required = append(required, key)
		}
	}
	return required, optional, nil
}

func stringAttributeList(resource Resource, name string) ([]string, error) {
	raw, ok := resource.Attributes[name]
	if !ok {
		return nil, nil
	}
	items, ok := raw.([]any)
	if !ok {
		return nil, fmt.Errorf("%s resource %q: attribute %q must be a list of strings", resource.Type, resource.Name, name)
	}
	out := make([]string, 0, len(items))
	for i, item := range items {
		text, ok := item.(string)
		if !ok || text == "" {
			return nil, fmt.Errorf("%s resource %q: attribute %s[%d] must be a non-empty string", resource.Type, resource.Name, name, i)
		}
		out = append(out, text)
	}
	return out, nil
}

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
