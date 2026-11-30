package manifest

import (
	"fmt"
	"regexp"
)

var (
	slugRE   = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
	regionRE = regexp.MustCompile(`^[a-z]{2}-[a-z]+-[0-9]+$`)
	keyRE    = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]*$`)
)

const maxSlugLength = 34

type refCheck struct {
	field string
	ref   string
	value string
}

func Validate(m *Manifest) Errors {
	var errs Errors
	add := func(field, format string, args ...any) {
		errs = append(errs, ValidationError{Field: field, Message: fmt.Sprintf(format, args...)})
	}

	if m.Version != 1 {
		add("version", "must be 1, got %d", m.Version)
	}
	if m.Defaults.Region != "" && !regionRE.MatchString(m.Defaults.Region) {
		add("defaults.region", "%q is not a region code", m.Defaults.Region)
	}
	if window := m.Defaults.RecoveryWindow; window != 0 && (window < 7 || window > 30) {
		add("defaults.recovery_window", "must be 0 or between 7 and 30, got %d", window)
	}

	planeNames := make(map[string]bool, len(m.Planes))
	for name := range m.Planes {
		planeNames[name] = true
	}
	for resourceType, schema := range m.Schema.Resources {
		for i, plane := range schema.Planes {
			if !planeNames[plane] {
				add(fmt.Sprintf("schema.resources.%s.planes[%d]", resourceType, i), "%q is not a declared plane", plane)
			}
		}
	}

	names := make(map[string]bool, len(m.Stacks))
	for _, stack := range m.Stacks {
		if stack.Name != "" {
			names[stack.Name] = true
		}
	}

	seenNames := map[string]bool{}
	seenSlugs := map[string]bool{}
	for i, stack := range m.Stacks {
		base := fmt.Sprintf("stacks[%d]", i)

		if stack.Name == "" {
			add(base+".name", "is required")
		} else if seenNames[stack.Name] {
			add(base+".name", "duplicate stack name %q", stack.Name)
		}
		seenNames[stack.Name] = true

		if stack.Slug == "" {
			add(base+".slug", "is required")
		} else {
			if seenSlugs[stack.Slug] {
				add(base+".slug", "duplicate slug %q", stack.Slug)
			}
			seenSlugs[stack.Slug] = true
			if len(stack.Slug) > maxSlugLength {
				add(base+".slug", "must be at most %d characters", maxSlugLength)
			}
			if !slugRE.MatchString(stack.Slug) {
				add(base+".slug", "%q must be lowercase letters, digits and hyphens", stack.Slug)
			}
		}

		if stack.Driver == "" {
			add(base+".driver", "is required")
		}
		if stack.Region != "" && !regionRE.MatchString(stack.Region) {
			add(base+".region", "%q is not a region code", stack.Region)
		}

		declaredKeys := map[string]bool{}
		resourceNames := map[string]bool{}
		resourcesByType := map[string]map[string]bool{}
		var refs []refCheck

		for j, resource := range stack.Resources {
			rbase := fmt.Sprintf("%s.resources[%d]", base, j)

			if resource.Type == "" {
				add(rbase+".type", "is required")
			}
			schema, known := m.Schema.Resources[resource.Type]
			if !known {
				add(rbase+".type", "unknown resource type %q", resource.Type)
			}
			if resource.Name == "" {
				add(rbase+".name", "is required")
			} else {
				if resourceNames[resource.Name] {
					add(rbase+".name", "duplicate resource name %q", resource.Name)
				}
				resourceNames[resource.Name] = true
				if resourcesByType[resource.Type] == nil {
					resourcesByType[resource.Type] = map[string]bool{}
				}
				resourcesByType[resource.Type][resource.Name] = true
			}

			if raw, ok := resource.Attributes["keys"]; ok {
				keys := stringList(raw)
				if len(keys) == 0 {
					add(rbase+".attributes.keys", "must be a list of key names")
				}
				for _, key := range keys {
					field := rbase + ".attributes.keys." + key
					if !keyRE.MatchString(key) {
						add(field, "%q is not a key name", key)
					}
					if declaredKeys[key] {
						add(field, "declared more than once in this stack")
					}
					declaredKeys[key] = true
				}
			}

			if !known {
				continue
			}
			for name, spec := range schema.Attributes {
				field := rbase + ".attributes." + name
				value, present := resource.Attributes[name]
				if name == "name" {
					field = rbase + ".name"
					value = resource.Name
					present = resource.Name != ""
				}
				if !present {
					if spec.Required {
						add(field, "is required")
					}
					continue
				}
				if !typeMatches(value, spec.Type) {
					add(field, "must be %s", spec.Type)
					continue
				}
				if len(spec.Enum) > 0 {
					if text, ok := asString(value); ok && !contains(spec.Enum, text) {
						add(field, "must be one of %v", spec.Enum)
					}
				}
				if spec.Pattern != "" {
					if text, ok := asString(value); ok {
						pattern, err := regexp.Compile(spec.Pattern)
						if err != nil {
							add(field, "has an invalid pattern in the schema: %v", err)
						} else if !pattern.MatchString(text) {
							add(field, "%q does not match %q", text, spec.Pattern)
						}
					}
				}
				if number, ok := asFloat(value); ok {
					if spec.Min != nil && number < *spec.Min {
						add(field, "must be at least %g", *spec.Min)
					}
					if spec.Max != nil && number > *spec.Max {
						add(field, "must be at most %g", *spec.Max)
					}
				}
				if spec.Ref != "" {
					if text, ok := asString(value); ok {
						refs = append(refs, refCheck{field: field, ref: spec.Ref, value: text})
					}
				}
			}
		}

		for _, check := range refs {
			if !resourcesByType[check.ref][check.value] {
				add(check.field, "%q does not name a declared %s resource", check.value, check.ref)
			}
		}

		for k, dependency := range stack.DependsOn {
			if !names[dependency] {
				add(fmt.Sprintf("%s.depends_on[%d]", base, k), "%q is not a declared stack", dependency)
			}
		}

		for k, binding := range stack.Consumes {
			cbase := fmt.Sprintf("%s.consumes[%d]", base, k)
			if binding.Key == "" {
				add(cbase+".key", "is required")
			} else if !declaredKeys[binding.Key] {
				add(cbase+".key", "%q is not declared by a resource in this stack", binding.Key)
			}
			if binding.Stack == "" {
				add(cbase+".stack", "is required")
			} else if !names[binding.Stack] {
				add(cbase+".stack", "%q is not a declared stack", binding.Stack)
			}
			if binding.Output == "" {
				add(cbase+".output", "is required")
			}
			if binding.Item == "" {
				add(cbase+".item", "is required")
			}
		}

		for k, rule := range stack.Rules {
			rbase := fmt.Sprintf("%s.rules[%d]", base, k)
			if rule.Kind == "" {
				add(rbase+".kind", "is required")
				continue
			}
			checkKey := func(param string) {
				text, ok := asString(rule.Params[param])
				switch {
				case !ok || text == "":
					add(rbase+"."+param, "is required")
				case !declaredKeys[text]:
					add(rbase+"."+param, "%q is not declared by a resource in this stack", text)
				}
			}
			switch rule.Kind {
			case "min_length":
				checkKey("key")
				if _, ok := asFloat(rule.Params["value"]); !ok {
					add(rbase+".value", "must be a number")
				}
			case "required_with":
				checkKey("trigger")
				checkKey("key")
				if _, ok := asFloat(rule.Params["min_length"]); !ok {
					add(rbase+".min_length", "must be a number")
				}
			case "url":
				checkKey("key")
				if _, ok := rule.Params["schemes"].([]any); !ok {
					add(rbase+".schemes", "must be a list")
				}
			}
		}
	}

	return errs
}

func asString(v any) (string, bool) {
	s, ok := v.(string)
	return s, ok
}

func asFloat(v any) (float64, bool) {
	switch n := v.(type) {
	case int:
		return float64(n), true
	case float64:
		return n, true
	}
	return 0, false
}

func stringList(v any) []string {
	items, ok := v.([]any)
	if !ok {
		return nil
	}
	out := make([]string, 0, len(items))
	for _, item := range items {
		if s, ok := item.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

func typeMatches(v any, typ string) bool {
	switch typ {
	case "string":
		_, ok := asString(v)
		return ok
	case "int":
		_, ok := v.(int)
		return ok
	case "float":
		switch v.(type) {
		case int, float64:
			return true
		}
		return false
	case "bool":
		_, ok := v.(bool)
		return ok
	case "list":
		_, ok := v.([]any)
		return ok
	case "map":
		_, ok := v.(map[string]any)
		return ok
	}
	return true
}

func contains(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}
