package manifest

import (
	"fmt"
	"maps"
	"math"
	"net/url"
	"regexp"
	"slices"
	"strings"
)

var (
	slugRE         = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
	regionRE       = regexp.MustCompile(`^[a-z]{2}-[a-z]+-[0-9]+$`)
	keyRE          = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]*$`)
	tfVarRE        = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
	roleRE         = regexp.MustCompile(`^[a-zA-Z0-9+=,.@_-]+$`)
	sidRE          = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9]*$`)
	actionRE       = regexp.MustCompile(`^[a-z0-9-]+:[A-Za-z*][A-Za-z0-9*]*$`)
	planeNameRE    = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
	tokenScanRE    = regexp.MustCompile(`\$\{[^}]*\}`)
	resourceTypeRE = regexp.MustCompile(`^[a-z_][a-z0-9_]*$`)
)

var validLayers = map[string]bool{"infra": true, "secrets": true, "deployment": true, "observability": true}

var manifestSources = map[string]bool{
	"region": true, "slug": true, "project": true, "recovery_window": true, "plane_endpoint": true,
}

var injectFormats = map[string]bool{"": true, "raw": true, "json": true, "csv_json": true}

// Bucket names are <project>-<slug>-tfstate-<12-digit account>: the
// project and slug lengths must together fit the 63-character S3 limit.
const maxBucketLength = 63

type refCheck struct {
	field string
	ref   string
	value string
}

type resourceIndex struct {
	declaredKeys    map[string]bool
	optionalKeys    map[string]bool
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

	componentIDs    map[string]bool
	outputOwners    map[string]string
	outputProviders map[string][]Component
	stackKeys       map[string]map[string]bool
	stackKeyOwners  map[string]map[string]string
	policyRefs      map[string]bool
	usedTypes       map[string]bool
	stackResSeen    map[string]bool
}

func Validate(m *Manifest) Errors {
	if m == nil {
		return Errors{{Field: "manifest", Message: "is nil"}}
	}
	v := &validator{
		m:               m,
		names:           make(map[string]bool, len(m.Stacks)),
		planeNames:      make(map[string]bool, len(m.Planes)),
		seenNames:       map[string]bool{},
		seenSlugs:       map[string]bool{},
		componentIDs:    map[string]bool{},
		outputOwners:    map[string]string{},
		outputProviders: map[string][]Component{},
		stackKeys:       map[string]map[string]bool{},
		stackKeyOwners:  map[string]map[string]string{},
		policyRefs:      map[string]bool{},
		usedTypes:       map[string]bool{},
		stackResSeen:    map[string]bool{},
	}
	for name := range m.Planes {
		v.planeNames[name] = true
	}
	for _, stack := range m.Stacks {
		if stack.Name != "" {
			v.names[stack.Name] = true
		}
	}
	for _, component := range m.Components {
		for _, output := range component.Provides {
			if output == "" {
				v.add("components."+component.ID+".provides", "output name must not be empty")
				continue
			}
			if owner, exists := v.outputOwners[output]; exists {
				v.add("components", "output %q is provided by both %q and %q", output, owner, component.ID)
			} else {
				v.outputOwners[output] = component.ID
			}
			v.outputProviders[output] = append(v.outputProviders[output], component)
		}
		if v.stackKeys[component.Stack] == nil {
			v.stackKeys[component.Stack] = map[string]bool{}
		}
		if v.stackKeyOwners[component.Stack] == nil {
			v.stackKeyOwners[component.Stack] = map[string]string{}
		}
		for _, resource := range component.Resources {
			v.usedTypes[resource.Type] = true
			schema, known := m.Schema.Resources[resource.Type]
			if !known || schema.TFVarShape != "values" {
				continue
			}
			for _, key := range stringList(resource.Attributes["keys"]) {
				if owner, exists := v.stackKeyOwners[component.Stack][key]; exists && owner != component.ID {
					v.add("components", "key %q is declared by both %q and %q in stack %q", key, owner, component.ID, component.Stack)
				}
				v.stackKeyOwners[component.Stack][key] = component.ID
				v.stackKeys[component.Stack][key] = true
			}
		}
	}

	v.manifest()
	v.layers()
	v.policies()
	for i, stack := range m.Stacks {
		v.stack(i, stack)
	}
	for i, component := range m.Components {
		v.component(i, component)
	}
	v.cycles()
	return v.errs
}

func (v *validator) cycles() {
	edges := map[string][]string{}
	for _, component := range v.m.Components {
		if component.Layer != "deployment" {
			continue
		}
		deps := map[string]bool{}
		for _, dep := range component.DependsOn {
			deps[dep] = true
		}
		for _, binding := range component.Consumes {
			for _, provider := range v.outputProviders[binding.Output] {
				deps[provider.ID] = true
			}
		}
		for dep := range deps {
			edges[component.ID] = append(edges[component.ID], dep)
		}
	}
	const (
		white = 0
		grey  = 1
		black = 2
	)
	state := map[string]int{}
	var visit func(id string, path []string)
	visit = func(id string, path []string) {
		switch state[id] {
		case black:
			return
		case grey:
			v.add("components."+id+".depends_on", "dependency cycle: %s -> %s", strings.Join(path, " -> "), id)
			return
		}
		state[id] = grey
		for _, dep := range edges[id] {
			if _, ok := v.componentIDs[dep]; ok {
				visit(dep, append(path, id))
			}
		}
		state[id] = black
	}
	for _, component := range v.m.Components {
		visit(component.ID, nil)
	}
}

func (v *validator) add(field, format string, args ...any) {
	v.errs = append(v.errs, ValidationError{Field: field, Message: fmt.Sprintf(format, args...)})
}

func (v *validator) manifest() {
	m := v.m
	if m.Version != 1 {
		v.add("version", "must be 1, got %d", m.Version)
	}
	if m.Project == "" {
		v.add("project", "is required")
	} else if !slugRE.MatchString(m.Project) {
		v.add("project", "%q must be lowercase letters, digits and hyphens", m.Project)
	}
	if len(m.Layers) == 0 {
		v.add("layers", "at least one layer is required")
	}
	if len(m.Stacks) == 0 {
		v.add("stacks", "at least one stack is required")
	}
	if m.Defaults.Region != "" && !regionRE.MatchString(m.Defaults.Region) {
		v.add("defaults.region", "%q is not a region code", m.Defaults.Region)
	}
	v.injectRules("defaults.inject", m.Defaults.Inject)
	for _, planeName := range slices.Sorted(maps.Keys(m.Planes)) {
		if !planeNameRE.MatchString(planeName) {
			v.add("planes."+planeName, "%q is not a plane name", planeName)
		}
		endpoint := m.Planes[planeName].Endpoint
		if endpoint != "" {
			parsed, err := url.Parse(endpoint)
			if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
				v.add("planes."+planeName+".endpoint", "%q is not an http(s) URL", endpoint)
			}
		}
	}
	seenTFVar := map[string]string{}
	for _, resourceType := range slices.Sorted(maps.Keys(m.Schema.Resources)) {
		schema := m.Schema.Resources[resourceType]
		base := "schema.resources." + resourceType
		for i, plane := range schema.Planes {
			if !v.planeNames[plane] {
				v.add(fmt.Sprintf("%s.planes[%d]", base, i), "%q is not a declared plane", plane)
			}
		}
		if schema.TFVar == "" {
			if v.usedTypes[resourceType] {
				v.add(base+".tf_var", "is required for resource types used by components")
			}
		} else {
			if !tfVarRE.MatchString(schema.TFVar) {
				v.add(base+".tf_var", "%q is not a variable name", schema.TFVar)
			}
			if other, dup := seenTFVar[schema.TFVar]; dup {
				v.add(base+".tf_var", "%q is also used by resource type %q; terraform variables must be unique per type", schema.TFVar, other)
			}
			seenTFVar[schema.TFVar] = resourceType
		}
		if schema.TFModule != "" && !tfVarRE.MatchString(schema.TFModule) {
			v.add(base+".tf_module", "%q is not a module name", schema.TFModule)
		}
		if schema.TFVarShape != "" && schema.TFVarShape != "ledger" && schema.TFVarShape != "values" {
			v.add(base+".tf_var_shape", "%q must be ledger or values", schema.TFVarShape)
		}
		for _, attrName := range slices.Sorted(maps.Keys(schema.Attributes)) {
			spec := schema.Attributes[attrName]
			afield := fmt.Sprintf("%s.attributes.%s", base, attrName)
			switch spec.Type {
			case "string", "int", "float", "bool", "list", "map":
			default:
				v.add(afield+".type", "%q is not a known field type (string, int, float, bool, list, map)", spec.Type)
				continue
			}
			if len(spec.Enum) > 0 && spec.Type != "string" {
				v.add(afield+".enum", "enum is only valid for string attributes")
			}
			if spec.Pattern != "" {
				if spec.Type != "string" {
					v.add(afield+".pattern", "pattern is only valid for string attributes")
				} else if _, err := regexp.Compile(spec.Pattern); err != nil {
					v.add(afield+".pattern", "invalid pattern: %v", err)
				}
			}
			if spec.Min != nil || spec.Max != nil {
				if spec.Type != "int" && spec.Type != "float" {
					v.add(afield+".minmax", "min/max are only valid for int and float attributes")
				} else if spec.Min != nil && spec.Max != nil && *spec.Min > *spec.Max {
					v.add(afield+".minmax", "min %g is greater than max %g", *spec.Min, *spec.Max)
				}
			}
			if spec.Ref != "" {
				if spec.Type != "string" {
					v.add(afield+".ref", "ref is only valid for string attributes")
				} else if _, known := m.Schema.Resources[spec.Ref]; !known {
					v.add(afield+".ref", "%q is not a declared resource type", spec.Ref)
				}
			}
		}
	}
}

func (v *validator) layers() {
	seenLayers := map[string]bool{}
	for i, layer := range v.m.Layers {
		base := fmt.Sprintf("layers[%d]", i)
		if !validLayers[layer.Name] {
			v.add(base+".name", "%q must be infra, secrets, deployment, or observability", layer.Name)
		}
		if seenLayers[layer.Name] {
			v.add(base+".name", "duplicate layer name %q", layer.Name)
		}
		seenLayers[layer.Name] = true
		for j, plane := range layer.Planes {
			if !v.planeNames[plane] {
				v.add(fmt.Sprintf("%s.planes[%d]", base, j), "%q is not a declared plane", plane)
			}
		}
		window := layer.Defaults.RecoveryWindow
		if window != 0 && (window < 7 || window > 30) {
			v.add(base+".defaults.recovery_window", "must be 0 or between 7 and 30, got %d", window)
		}
		v.injectRules(base+".defaults.inject", layer.Defaults.Inject)
		for j, stack := range layer.Stacks {
			v.injectRules(fmt.Sprintf("%s.stacks[%d].inject", base, j), stack.Inject)
		}
	}
}

func (v *validator) policies() {
	for _, name := range slices.Sorted(maps.Keys(v.m.Policies)) {
		if len(v.m.Policies[name]) == 0 {
			v.add("policies."+name, "must declare at least one statement")
		}
		v.policyStatements("policies."+name, v.m.Policies[name])
	}
	v.policyNames("defaults.seeder_policy", v.m.Defaults.SeederPolicy)
	for i, stack := range v.m.Stacks {
		v.policyNames(fmt.Sprintf("stacks[%d].seeder_policy", i), stack.SeederPolicy)
		// Statement ids must be unique across the merged policy set
		// (defaults first, then the stack's own policies).
		sids := map[string]bool{}
		effective := append([]string{}, v.m.Defaults.SeederPolicy...)
		effective = append(effective, stack.SeederPolicy...)
		for _, policyName := range effective {
			for _, statement := range v.m.Policies[policyName] {
				if sids[statement.Sid] {
					v.add(fmt.Sprintf("stacks[%d].seeder_policy", i), "duplicate statement id %q across merged policies for stack %q", statement.Sid, stack.Name)
				}
				sids[statement.Sid] = true
			}
		}
	}
	for _, name := range slices.Sorted(maps.Keys(v.m.Policies)) {
		if !v.policyRefs[name] {
			v.add("policies."+name, "is not referenced by any stack")
		}
	}
}

func (v *validator) policyNames(base string, names []string) {
	seen := map[string]bool{}
	for i, name := range names {
		field := fmt.Sprintf("%s[%d]", base, i)
		if seen[name] {
			v.add(field, "duplicate policy %q", name)
			continue
		}
		seen[name] = true
		if _, ok := v.m.Policies[name]; !ok {
			v.add(field, "%q is not a declared policy", name)
			continue
		}
		v.policyRefs[name] = true
	}
}

func (v *validator) stack(i int, stack Stack) {
	base := fmt.Sprintf("stacks[%d]", i)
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
		if bucketLen := len(v.m.Project) + 1 + len(stack.Slug) + len("-tfstate-") + 12; bucketLen > maxBucketLength {
			v.add(base+".slug", "state bucket name %q would be %d characters, over the %d-character S3 limit", v.m.Project+"-"+stack.Slug+"-tfstate-xxxxxxxxxxxx", bucketLen, maxBucketLength)
		}
		if !slugRE.MatchString(stack.Slug) {
			v.add(base+".slug", "%q must be lowercase letters, digits and hyphens", stack.Slug)
		}
	}
	if stack.Driver == "" {
		v.add(base+".driver", "is required")
	} else if stack.Driver != "terraform" {
		v.add(base+".driver", "%q is not a known driver (terraform)", stack.Driver)
	}
	if stack.Region != "" && !regionRE.MatchString(stack.Region) {
		v.add(base+".region", "%q is not a region code", stack.Region)
	}
	if stack.SeederRole != "" && !roleRE.MatchString(stack.SeederRole) {
		v.add(base+".seeder_role", "%q is not an IAM role name", stack.SeederRole)
	}
	if len(stack.SeederRole) > 64 {
		v.add(base+".seeder_role", "must be at most 64 characters")
	}
	v.injectRules(base+".inject", stack.Inject)
}

func (v *validator) component(i int, component Component) {
	base := fmt.Sprintf("components[%d]", i)
	if component.ID == "" {
		v.add(base+".id", "is required")
	} else {
		if v.componentIDs[component.ID] {
			v.add(base+".id", "duplicate component id %q", component.ID)
		}
		v.componentIDs[component.ID] = true
	}
	if !validLayers[component.Layer] {
		v.add(base+".layer", "%q must be infra, secrets, deployment, or observability", component.Layer)
	}
	if !v.names[component.Stack] {
		v.add(base+".stack", "%q is not a declared stack", component.Stack)
	}
	for j, plane := range component.Planes {
		if !v.planeNames[plane] {
			v.add(fmt.Sprintf("%s.planes[%d]", base, j), "%q is not a declared plane", plane)
		}
	}
	if component.Layer != "deployment" && len(component.DependsOn) > 0 {
		v.add(base+".depends_on", "only deployment components may declare dependencies")
	}
	if component.Layer != "deployment" && len(component.Consumes) > 0 {
		v.add(base+".consumes", "only deployment components may declare consumes bindings")
	}
	seenDeps := map[string]bool{}
	for j, dependency := range component.DependsOn {
		if seenDeps[dependency] {
			v.add(fmt.Sprintf("%s.depends_on[%d]", base, j), "duplicate dependency %q", dependency)
		}
		seenDeps[dependency] = true
		if !v.componentIDs[dependency] {
			// A dependency may be declared later in the list.
			found := false
			for _, candidate := range v.m.Components {
				if candidate.ID == dependency {
					found = true
					break
				}
			}
			if !found {
				v.add(fmt.Sprintf("%s.depends_on[%d]", base, j), "%q is not a declared component", dependency)
			}
		}
	}

	index := v.resources(base, component.Stack, component.Resources)
	v.refs(index)
	v.consumes(base, component, index)
	v.rules(base, component.Rules, index)
}

func (v *validator) resources(base, stackName string, resources []Resource) resourceIndex {
	index := resourceIndex{
		declaredKeys:    map[string]bool{},
		optionalKeys:    map[string]bool{},
		resourceNames:   map[string]bool{},
		resourcesByType: map[string]map[string]bool{},
	}
	for j, resource := range resources {
		rbase := fmt.Sprintf("%s.resources[%d]", base, j)
		if resource.Type == "" {
			v.add(rbase+".type", "is required")
		}
		schema, known := v.m.Schema.Resources[resource.Type]
		if !known {
			v.add(rbase+".type", "unknown resource type %q", resource.Type)
		} else if schema.TFVarShape != "values" && schema.TFModule == "" {
			v.add(rbase+".type", "%q has no tf_module", resource.Type)
		}
		if resource.Name == "" {
			v.add(rbase+".name", "is required")
		} else {
			stackKey := stackName + "\x00" + resource.Type + "\x00" + resource.Name
			if v.stackResSeen[stackKey] {
				v.add(rbase+".name", "duplicate %s resource named %q in stack %q", resource.Type, resource.Name, stackName)
			}
			v.stackResSeen[stackKey] = true
			index.resourceNames[resource.Name] = true
			if index.resourcesByType[resource.Type] == nil {
				index.resourcesByType[resource.Type] = map[string]bool{}
			}
			index.resourcesByType[resource.Type][resource.Name] = true
		}
		resourceKeys := map[string]bool{}
		if known && schema.TFVarShape == "values" {
			if raw, present := resource.Attributes["keys"]; !present {
				v.add(rbase+".attributes.keys", "is required for values-shaped resources")
			} else if len(v.strictStringList(rbase+".attributes.keys", raw)) == 0 {
				v.add(rbase+".attributes.keys", "must not be empty for values-shaped resources")
			}
			if raw, ok := resource.Attributes["keys"]; ok {
				for _, key := range v.strictStringList(rbase+".attributes.keys", raw) {
					field := rbase + ".attributes.keys." + key
					if !keyRE.MatchString(key) {
						v.add(field, "%q is not a key name", key)
					}
					if index.declaredKeys[key] {
						v.add(field, "declared more than once")
					}
					index.declaredKeys[key] = true
					resourceKeys[key] = true
				}
			}
			if raw, ok := resource.Attributes["optional_keys"]; ok {
				seenOptional := map[string]bool{}
				for _, key := range v.strictStringList(rbase+".attributes.optional_keys", raw) {
					field := rbase + ".attributes.optional_keys." + key
					if !keyRE.MatchString(key) {
						v.add(field, "%q is not a key name", key)
					}
					if seenOptional[key] {
						v.add(field, "listed more than once")
					}
					seenOptional[key] = true
					if !resourceKeys[key] {
						v.add(field, "%q is not declared in this resource's keys", key)
						continue
					}
					index.optionalKeys[key] = true
				}
			}
		} else {
			if _, ok := resource.Attributes["keys"]; ok {
				v.add(rbase+".attributes.keys", "keys is only valid on values-shaped resource types")
			}
			if _, ok := resource.Attributes["optional_keys"]; ok {
				v.add(rbase+".attributes.optional_keys", "optional_keys is only valid on values-shaped resource types")
			}
		}
		if !known {
			continue
		}
		for _, name := range slices.Sorted(maps.Keys(schema.Attributes)) {
			v.attribute(rbase, name, schema.Attributes[name], resource, &index)
		}
		for _, name := range slices.Sorted(maps.Keys(resource.Attributes)) {
			if _, ok := schema.Attributes[name]; !ok {
				v.add(rbase+".attributes."+name, "unknown attribute %q for resource type %q", name, resource.Type)
			}
		}
	}
	return index
}

func (v *validator) attribute(rbase, name string, spec FieldSchema, resource Resource, index *resourceIndex) {
	field := rbase + ".attributes." + name
	value, present := resource.Attributes[name]
	if name == "name" {
		field = rbase + ".name"
		value = resource.Name
		present = resource.Name != ""
		if declared, ok := resource.Attributes["name"]; ok {
			if text, isStr := asString(declared); !isStr || text != resource.Name {
				v.add(field, "attributes.name %q conflicts with the resource name", fmt.Sprint(declared))
			}
		}
	}
	if !present {
		if spec.Required {
			v.add(field, "is required")
		}
		return
	}
	if spec.Required {
		switch typed := value.(type) {
		case nil:
			v.add(field, "is required")
			return
		case string:
			if typed == "" {
				v.add(field, "is required (empty value does not satisfy a required attribute)")
				return
			}
		case []any:
			if len(typed) == 0 {
				v.add(field, "is required (empty list does not satisfy a required attribute)")
				return
			}
		}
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
			// Invalid patterns are reported once at schema level.
			if pattern, err := regexp.Compile(spec.Pattern); err == nil && !pattern.MatchString(text) {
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
		// An empty string means "no reference" (e.g. a terminal queue's
		// empty dlq), not a reference to a resource named "".
		if text, ok := asString(value); ok && text != "" {
			index.refs = append(index.refs, refCheck{field: field, ref: spec.Ref, value: text})
		}
	}
}

func (v *validator) refs(index resourceIndex) {
	for _, check := range index.refs {
		if !index.resourcesByType[check.ref][check.value] {
			v.add(check.field, "%q is not a declared %s resource in the same component (references must be within the same component)", check.value, check.ref)
		}
	}
}

func (v *validator) consumes(base string, component Component, _ resourceIndex) {
	keys := v.stackKeys[component.Stack]
	seenBindings := map[string]bool{}
	for k, binding := range component.Consumes {
		if binding.Key != "" {
			if seenBindings[binding.Key] {
				v.add(fmt.Sprintf("%s.consumes[%d].key", base, k), "duplicate consumes binding for key %q", binding.Key)
			}
			seenBindings[binding.Key] = true
		}
		cbase := fmt.Sprintf("%s.consumes[%d]", base, k)
		if binding.Key == "" {
			v.add(cbase+".key", "is required")
		} else if !keys[binding.Key] {
			v.add(cbase+".key", "%q is not declared by a resource in stack %q", binding.Key, component.Stack)
		}
		if binding.Stack == "" {
			v.add(cbase+".stack", "is required")
		} else if !v.names[binding.Stack] {
			v.add(cbase+".stack", "%q is not a declared stack", binding.Stack)
		}
		providers := v.outputProviders[binding.Output]
		if binding.Output == "" || len(providers) == 0 {
			v.add(cbase+".output", "%q is not provided by any component", binding.Output)
		}
		var matching []Component
		for _, provider := range providers {
			if provider.Stack == binding.Stack {
				matching = append(matching, provider)
			}
		}
		if len(providers) > 0 && len(matching) == 0 {
			v.add(cbase+".output", "%q is not provided by any component in stack %q", binding.Output, binding.Stack)
		}
		for _, provider := range matching {
			if provider.ID == component.ID {
				v.add(cbase+".output", "component %q must not consume its own output %q", component.ID, binding.Output)
			}
		}
		if binding.Item == "" {
			v.add(cbase+".item", "is required")
		} else if len(matching) > 0 {
			found := false
			for _, provider := range matching {
				for _, resource := range provider.Resources {
					if resource.Name != binding.Item {
						continue
					}
					// The item must be a module-backed resource of the
					// provider, not merely any resource sharing the name.
					if schema, ok := v.m.Schema.Resources[resource.Type]; ok && schema.TFModule != "" {
						found = true
					}
				}
			}
			if !found {
				v.add(cbase+".item", "%q is not a module resource of the %q provider", binding.Item, binding.Output)
			}
		}
	}
}

func (v *validator) rules(base string, rules []Rule, index resourceIndex) {
	for k, rule := range rules {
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
				v.add(rbase+"."+param, "%q is not declared by a resource in this component", text)
			}
		}
		checkFloor := func(param string) {
			floor, ok := asFloat(rule.Params[param])
			if !ok {
				v.add(rbase+"."+param, "must be a number")
				return
			}
			if floor < 0 || floor != math.Trunc(floor) {
				v.add(rbase+"."+param, "must be a non-negative whole number")
			}
		}
		allowedParams := map[string]map[string]bool{
			"min_length":    {"key": true, "value": true},
			"required_with": {"trigger": true, "key": true, "min_length": true},
			"url":           {"key": true, "schemes": true},
		}
		for param := range rule.Params {
			if allowed, known := allowedParams[rule.Kind]; known && !allowed[param] {
				v.add(rbase+"."+param, "unknown parameter %q for rule kind %q", param, rule.Kind)
			}
		}
		switch rule.Kind {
		case "min_length":
			checkKey("key")
			checkFloor("value")
			if key, ok := asString(rule.Params["key"]); ok && index.optionalKeys[key] {
				v.add(rbase+".key", "%q is declared optional but has an unconditional min_length rule", key)
			}
		case "required_with":
			checkKey("trigger")
			checkKey("key")
			checkFloor("min_length")
			if trigger, ok1 := asString(rule.Params["trigger"]); ok1 {
				if key, ok2 := asString(rule.Params["key"]); ok2 && trigger == key && trigger != "" {
					v.add(rbase+".trigger", "trigger must differ from key (self-triggering rule is meaningless)")
				}
			}
		case "url":
			checkKey("key")
			schemes, ok := rule.Params["schemes"].([]any)
			if !ok {
				v.add(rbase+".schemes", "must be a list")
			} else if len(schemes) == 0 {
				v.add(rbase+".schemes", "must not be empty")
			} else {
				for i, scheme := range schemes {
					if text, isStr := asString(scheme); !isStr || text == "" {
						v.add(fmt.Sprintf("%s.schemes[%d]", rbase, i), "must be a non-empty string")
					}
				}
			}
		default:
			v.add(rbase+".kind", "unknown rule kind %q", rule.Kind)
		}
	}
}

func (v *validator) injectRules(base string, rules []InjectRule) {
	for i, rule := range rules {
		rbase := fmt.Sprintf("%s[%d]", base, i)
		if rule.Var == "" {
			v.add(rbase+".var", "is required")
		} else if !tfVarRE.MatchString(rule.Var) {
			v.add(rbase+".var", "%q is not an environment variable name", rule.Var)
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

func (v *validator) policyStatements(base string, statements []PolicyStatement) {
	sids := map[string]bool{}
	for i, statement := range statements {
		rbase := fmt.Sprintf("%s[%d]", base, i)
		if !sidRE.MatchString(statement.Sid) {
			v.add(rbase+".sid", "%q is not a statement id", statement.Sid)
		} else if sids[statement.Sid] {
			v.add(rbase+".sid", "duplicate statement id %q", statement.Sid)
		}
		sids[statement.Sid] = true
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
			if resource == "" {
				v.add(rfield, "must not be empty")
				continue
			}
			matches := tokenScanRE.FindAllStringSubmatch(resource, -1)
			if strings.Count(resource, "${") != len(matches) {
				v.add(rfield, "contains an unclosed or malformed placeholder (every ${ must have a closing })")
			}
			resourceTokens := 0
			for _, match := range matches {
				token := match[0]
				switch {
				case token == "${account}" || token == "${region}" || token == "${slug}" || token == "${project}" || token == "${bucket}":
				case strings.HasPrefix(token, "${resources:") && strings.HasSuffix(token, "}"):
					resourceTokens++
					typeName := strings.TrimSuffix(strings.TrimPrefix(token, "${resources:"), "}")
					if !resourceTypeRE.MatchString(typeName) {
						v.add(rfield, "malformed resource placeholder %q", token)
					} else if _, known := v.m.Schema.Resources[typeName]; !known {
						v.add(rfield, "%q is not a declared resource type", typeName)
					}
				default:
					v.add(rfield, "unknown or malformed placeholder %q", token)
				}
			}
			if resourceTokens > 1 {
				v.add(rfield, "may declare at most one resource placeholder")
			}
		}
	}
}

func isScalar(v any) bool {
	switch n := v.(type) {
	case string, int, int64, uint64, bool:
		return true
	case float32:
		f := float64(n)
		return !math.IsInf(f, 0) && !math.IsNaN(f)
	case float64:
		return !math.IsInf(n, 0) && !math.IsNaN(n)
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

func (v *validator) strictStringList(field string, raw any) []string {
	items, ok := raw.([]any)
	if !ok {
		v.add(field, "must be a list of strings")
		return nil
	}
	out := make([]string, 0, len(items))
	for i, item := range items {
		text, ok := item.(string)
		if !ok || text == "" {
			v.add(fmt.Sprintf("%s[%d]", field, i), "must be a non-empty string")
			continue
		}
		out = append(out, text)
	}
	return out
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
	return false
}
