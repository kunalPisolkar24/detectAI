package manifest

import (
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
)

var (
	slugRE   = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
	regionRE = regexp.MustCompile(`^[a-z]{2}-[a-z]+-[0-9]+$`)
	keyRE    = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]*$`)
	tfVarRE  = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
	roleRE   = regexp.MustCompile(`^[a-zA-Z0-9+=,.@_-]+$`)
	sidRE    = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9]*$`)
	actionRE = regexp.MustCompile(`^[a-z0-9-]+:[A-Za-z*][A-Za-z0-9*]*$`)
	tokenRE  = regexp.MustCompile(`\$\{([a-z_]+)(?::[a-z_]+)?\}`)
)

var manifestSources = map[string]bool{
	"region": true, "slug": true, "recovery_window": true, "plane_endpoint": true,
}

var injectFormats = map[string]bool{"": true, "raw": true, "json": true, "csv_json": true}

const maxSlugLength = 34

type refCheck struct {
	field string
	ref   string
	value string
}

type stackIndex struct {
	declaredKeys    map[string]bool
	resourceNames   map[string]bool
	resourcesByType map[string]map[string]bool
	refs            []refCheck
}

type validator struct {
	m          *Manifest
	errs       Errors
	names      map[string]bool
	planeNames map[string]bool
	seenNames  map[string]bool
	seenSlugs  map[string]bool
}

func Validate(m *Manifest) Errors {
	v := &validator{
		m:          m,
		names:      make(map[string]bool, len(m.Stacks)),
		planeNames: make(map[string]bool, len(m.Planes)),
		seenNames:  map[string]bool{},
		seenSlugs:  map[string]bool{},
	}
	for name := range m.Planes {
		v.planeNames[name] = true
	}
	for _, stack := range m.Stacks {
		if stack.Name != "" {
			v.names[stack.Name] = true
		}
	}
	v.manifest()
	for i, stack := range m.Stacks {
		v.stack(i, stack)
	}
	v.components()
	return v.errs
}

func (v *validator) add(field, format string, args ...any) {
	v.errs = append(v.errs, ValidationError{Field: field, Message: fmt.Sprintf(format, args...)})
}

func (v *validator) manifest() {
	m := v.m
	if m.Version != 1 {
		v.add("version", "must be 1, got %d", m.Version)
	}
	if m.Defaults.Region != "" && !regionRE.MatchString(m.Defaults.Region) {
		v.add("defaults.region", "%q is not a region code", m.Defaults.Region)
	}
	if window := m.Defaults.RecoveryWindow; window != 0 && (window < 7 || window > 30) {
		v.add("defaults.recovery_window", "must be 0 or between 7 and 30, got %d", window)
	}

	for _, resourceType := range slices.Sorted(maps.Keys(m.Schema.Resources)) {
		schema := m.Schema.Resources[resourceType]
		for i, plane := range schema.Planes {
			if !v.planeNames[plane] {
				v.add(fmt.Sprintf("schema.resources.%s.planes[%d]", resourceType, i), "%q is not a declared plane", plane)
			}
		}
		if schema.TFVar != "" && !tfVarRE.MatchString(schema.TFVar) {
			v.add("schema.resources."+resourceType+".tf_var", "%q is not a variable name", schema.TFVar)
		}
		if schema.TFVarShape != "" && schema.TFVarShape != "ledger" && schema.TFVarShape != "values" {
			v.add("schema.resources."+resourceType+".tf_var_shape", "%q must be ledger or values", schema.TFVarShape)
		}
	}
	v.injectRules("defaults.inject", m.Defaults.Inject)
	v.policyStatements("defaults.seeder_policy", m.Defaults.SeederPolicy)
}

func (v *validator) stack(i int, stack Stack) {
	base := fmt.Sprintf("stacks[%d]", i)
	v.identity(base, stack)
	index := v.resources(base, stack)
	v.refs(index)
	v.dependsOn(base, stack)
	v.consumes(base, stack, index)
	v.rules(base, stack, index)
	v.injectRules(base+".inject", stack.Inject)
	v.policyStatements(base+".seeder_policy", stack.SeederPolicy)
}

func (v *validator) identity(base string, stack Stack) {
	if stack.Name == "" {
		v.add(base+".name", "is required")
	} else if v.seenNames[stack.Name] {
		v.add(base+".name", "duplicate stack name %q", stack.Name)
	}
	v.seenNames[stack.Name] = true

	if stack.Slug == "" {
		v.add(base+".slug", "is required")
	} else {
		if v.seenSlugs[stack.Slug] {
			v.add(base+".slug", "duplicate slug %q", stack.Slug)
		}
		v.seenSlugs[stack.Slug] = true
		if len(stack.Slug) > maxSlugLength {
			v.add(base+".slug", "must be at most %d characters", maxSlugLength)
		}
		if !slugRE.MatchString(stack.Slug) {
			v.add(base+".slug", "%q must be lowercase letters, digits and hyphens", stack.Slug)
		}
	}

	if stack.Driver == "" {
		v.add(base+".driver", "is required")
	}
	if stack.Region != "" && !regionRE.MatchString(stack.Region) {
		v.add(base+".region", "%q is not a region code", stack.Region)
	}
	if stack.SeederRole != "" && !roleRE.MatchString(stack.SeederRole) {
		v.add(base+".seeder_role", "%q is not an IAM role name", stack.SeederRole)
	}
}

func (v *validator) resources(base string, stack Stack) stackIndex {
	index := stackIndex{
		declaredKeys:    map[string]bool{},
		resourceNames:   map[string]bool{},
		resourcesByType: map[string]map[string]bool{},
	}

	for j, resource := range stack.Resources {
		rbase := fmt.Sprintf("%s.resources[%d]", base, j)

		if resource.Type == "" {
			v.add(rbase+".type", "is required")
		}
		schema, known := v.m.Schema.Resources[resource.Type]
		if !known {
			v.add(rbase+".type", "unknown resource type %q", resource.Type)
		}
		if resource.Name == "" {
			v.add(rbase+".name", "is required")
		} else {
			if index.resourceNames[resource.Name] {
				v.add(rbase+".name", "duplicate resource name %q", resource.Name)
			}
			index.resourceNames[resource.Name] = true
			if index.resourcesByType[resource.Type] == nil {
				index.resourcesByType[resource.Type] = map[string]bool{}
			}
			index.resourcesByType[resource.Type][resource.Name] = true
		}

		if raw, ok := resource.Attributes["keys"]; ok {
			keys := stringList(raw)
			if len(keys) == 0 {
				v.add(rbase+".attributes.keys", "must be a list of key names")
			}
			for _, key := range keys {
				field := rbase + ".attributes.keys." + key
				if !keyRE.MatchString(key) {
					v.add(field, "%q is not a key name", key)
				}
				if index.declaredKeys[key] {
					v.add(field, "declared more than once in this stack")
				}
				index.declaredKeys[key] = true
			}
		}

		if !known {
			continue
		}
		for _, name := range slices.Sorted(maps.Keys(schema.Attributes)) {
			v.attribute(rbase, name, schema.Attributes[name], resource, &index)
		}
	}
	return index
}

func (v *validator) attribute(rbase, name string, spec FieldSchema, resource Resource, index *stackIndex) {
	field := rbase + ".attributes." + name
	value, present := resource.Attributes[name]
	if name == "name" {
		field = rbase + ".name"
		value = resource.Name
		present = resource.Name != ""
	}
	if !present {
		if spec.Required {
			v.add(field, "is required")
		}
		return
	}
	if !typeMatches(value, spec.Type) {
		v.add(field, "must be %s", spec.Type)
		return
	}
	if len(spec.Enum) > 0 {
		if text, ok := asString(value); ok && !slices.Contains(spec.Enum, text) {
			v.add(field, "must be one of %v", spec.Enum)
		}
	}
	if spec.Pattern != "" {
		if text, ok := asString(value); ok {
			pattern, err := regexp.Compile(spec.Pattern)
			if err != nil {
				v.add(field, "has an invalid pattern in the schema: %v", err)
			} else if !pattern.MatchString(text) {
				v.add(field, "%q does not match %q", text, spec.Pattern)
			}
		}
	}
	if number, ok := asFloat(value); ok {
		if spec.Min != nil && number < *spec.Min {
			v.add(field, "must be at least %g", *spec.Min)
		}
		if spec.Max != nil && number > *spec.Max {
			v.add(field, "must be at most %g", *spec.Max)
		}
	}
	if spec.Ref != "" {
		if text, ok := asString(value); ok {
			index.refs = append(index.refs, refCheck{field: field, ref: spec.Ref, value: text})
		}
	}
}

func (v *validator) refs(index stackIndex) {
	for _, check := range index.refs {
		if !index.resourcesByType[check.ref][check.value] {
			v.add(check.field, "%q does not name a declared %s resource", check.value, check.ref)
		}
	}
}

func (v *validator) dependsOn(base string, stack Stack) {
	for k, dependency := range stack.DependsOn {
		if !v.names[dependency] {
			v.add(fmt.Sprintf("%s.depends_on[%d]", base, k), "%q is not a declared stack", dependency)
		}
	}
}

func (v *validator) consumes(base string, stack Stack, index stackIndex) {
	for k, binding := range stack.Consumes {
		cbase := fmt.Sprintf("%s.consumes[%d]", base, k)
		if binding.Key == "" {
			v.add(cbase+".key", "is required")
		} else if !index.declaredKeys[binding.Key] {
			v.add(cbase+".key", "%q is not declared by a resource in this stack", binding.Key)
		}
		if binding.Stack == "" {
			v.add(cbase+".stack", "is required")
		} else if !v.names[binding.Stack] {
			v.add(cbase+".stack", "%q is not a declared stack", binding.Stack)
		}
		if binding.Output == "" {
			v.add(cbase+".output", "is required")
		}
		if binding.Item == "" {
			v.add(cbase+".item", "is required")
		}
	}
}

func (v *validator) rules(base string, stack Stack, index stackIndex) {
	for k, rule := range stack.Rules {
		rbase := fmt.Sprintf("%s.rules[%d]", base, k)
		if rule.Kind == "" {
			v.add(rbase+".kind", "is required")
			continue
		}
		checkKey := func(param string) {
			text, ok := asString(rule.Params[param])
			switch {
			case !ok || text == "":
				v.add(rbase+"."+param, "is required")
			case !index.declaredKeys[text]:
				v.add(rbase+"."+param, "%q is not declared by a resource in this stack", text)
			}
		}
		switch rule.Kind {
		case "min_length":
			checkKey("key")
			if _, ok := asFloat(rule.Params["value"]); !ok {
				v.add(rbase+".value", "must be a number")
			}
		case "required_with":
			checkKey("trigger")
			checkKey("key")
			if _, ok := asFloat(rule.Params["min_length"]); !ok {
				v.add(rbase+".min_length", "must be a number")
			}
		case "url":
			checkKey("key")
			if _, ok := rule.Params["schemes"].([]any); !ok {
				v.add(rbase+".schemes", "must be a list")
			}
		}
	}
}

func (v *validator) injectRules(base string, rules []InjectRule) {
	for i, rule := range rules {
		rbase := fmt.Sprintf("%s[%d]", base, i)
		if rule.Var == "" {
			v.add(rbase+".var", "is required")
		}
		sources := 0
		if rule.Value != nil {
			sources++
			if !isScalar(rule.Value) {
				v.add(rbase+".value", "must be a scalar")
			}
		}
		if rule.Values != "" {
			sources++
		}
		if rule.Manifest != "" {
			sources++
			if !manifestSources[rule.Manifest] {
				v.add(rbase+".manifest", "unknown source %q", rule.Manifest)
			}
		}
		if sources != 1 {
			v.add(rbase, "needs exactly one source: value, values, or manifest")
		}
		if rule.Default != nil && !isScalar(rule.Default) {
			v.add(rbase+".default", "must be a scalar")
		}
		if !injectFormats[rule.Format] {
			v.add(rbase+".format", "must be raw, json, or csv_json")
		}
		for j, plane := range rule.Planes {
			if !v.planeNames[plane] {
				v.add(fmt.Sprintf("%s.planes[%d]", rbase, j), "%q is not a declared plane", plane)
			}
		}
	}
}

func (v *validator) components() {
	validLayers := map[string]bool{"infra": true, "secrets": true, "deployment": true, "observability": true}
	ids := map[string]bool{}
	for i, component := range v.m.Components {
		base := fmt.Sprintf("components[%d]", i)
		if component.ID == "" {
			v.add(base+".id", "is required")
		} else {
			if ids[component.ID] {
				v.add(base+".id", "duplicate component id %q", component.ID)
			}
			ids[component.ID] = true
		}
		if !validLayers[component.Layer] {
			v.add(base+".layer", "%q must be infra, secrets, deployment, or observability", component.Layer)
		}
		if !v.names[component.Stack] {
			v.add(base+".stack", "%q is not a declared stack", component.Stack)
		}
		if component.Layer != "deployment" && len(component.DependsOn) > 0 {
			v.add(base+".depends_on", "only deployment components may declare dependencies")
		}
		for j, resource := range component.Resources {
			rbase := fmt.Sprintf("%s.resources[%d]", base, j)
			schema, known := v.m.Schema.Resources[resource.Type]
			if !known {
				v.add(rbase+".type", "unknown resource type %q", resource.Type)
				continue
			}
			if schema.TFModule == "" {
				v.add(rbase+".type", "%q has no tf_module", resource.Type)
			}
			declared := false
			for _, stack := range v.m.Stacks {
				if stack.Name != component.Stack {
					continue
				}
				for _, item := range stack.Resources {
					if item.Type == resource.Type && item.Name == resource.Name {
						declared = true
					}
				}
			}
			if !declared {
				v.add(rbase+".name", "%q is not a declared %s in %q", resource.Name, resource.Type, component.Stack)
			}
		}
	}
	for i, component := range v.m.Components {
		for j, name := range component.DependsOn {
			if !ids[name] {
				v.add(fmt.Sprintf("components[%d].depends_on[%d]", i, j), "%q is not a declared component", name)
			}
		}
	}
}

func (v *validator) policyStatements(base string, statements []PolicyStatement) {
	for i, statement := range statements {
		rbase := fmt.Sprintf("%s[%d]", base, i)
		if !sidRE.MatchString(statement.Sid) {
			v.add(rbase+".sid", "%q is not a statement id", statement.Sid)
		}
		if len(statement.Actions) == 0 {
			v.add(rbase+".actions", "must not be empty")
		}
		for j, action := range statement.Actions {
			if !actionRE.MatchString(action) {
				v.add(fmt.Sprintf("%s.actions[%d]", rbase, j), "%q is not an IAM action", action)
			}
		}
		if len(statement.Resources) == 0 {
			v.add(rbase+".resources", "must not be empty")
		}
		for j, resource := range statement.Resources {
			rfield := fmt.Sprintf("%s.resources[%d]", rbase, j)
			matches := tokenRE.FindAllStringSubmatch(resource, -1)
			resourceTokens := 0
			for _, match := range matches {
				if match[1] == "resources" {
					resourceTokens++
				}
			}
			if resourceTokens > 1 {
				v.add(rfield, "may declare at most one resource placeholder")
			}
			for _, match := range matches {
				switch match[1] {
				case "account", "region", "slug", "bucket":
				case "resources":
					typeName := strings.TrimSuffix(strings.TrimPrefix(match[0], "${resources:"), "}")
					if _, known := v.m.Schema.Resources[typeName]; !known {
						v.add(rfield, "%q is not a declared resource type", typeName)
					}
				default:
					v.add(rfield, "unknown placeholder %q", match[1])
				}
			}
		}
	}
}

func isScalar(v any) bool {
	switch v.(type) {
	case string, int, float64, bool:
		return true
	}
	return false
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
