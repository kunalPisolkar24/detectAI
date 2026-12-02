package carrier

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/manifest"
)

var resourceTokenRE = regexp.MustCompile(`\$\{resources:([a-z_]+)\}`)

func BuildPolicy(m *manifest.Manifest, stack manifest.Stack, account, region string) (map[string]any, error) {
	names := append([]string{}, m.Defaults.SeederPolicy...)
	names = append(names, stack.SeederPolicy...)
	seen := map[string]bool{}
	statements := make([]manifest.PolicyStatement, 0, len(names))
	for _, name := range names {
		if seen[name] {
			continue
		}
		seen[name] = true
		block, ok := m.Policies[name]
		if !ok {
			return nil, fmt.Errorf("unknown policy %q", name)
		}
		statements = append(statements, block...)
	}

	built := make([]map[string]any, 0, len(statements))
	for _, statement := range statements {
		resources, err := expandResources(m, stack, statement.Resources, account, region)
		if err != nil {
			return nil, err
		}
		if len(resources) == 0 {
			continue
		}
		built = append(built, map[string]any{
			"Sid":      statement.Sid,
			"Effect":   "Allow",
			"Action":   append([]string{}, statement.Actions...),
			"Resource": resources,
		})
	}
	return map[string]any{"Version": "2012-10-17", "Statement": built}, nil
}

func expandResources(m *manifest.Manifest, stack manifest.Stack, templates []string, account, region string) ([]string, error) {
	replacer := strings.NewReplacer(
		"${account}", account,
		"${region}", region,
		"${slug}", stack.Slug,
		"${bucket}", "detectai-"+stack.Slug+"-tfstate-"+account,
	)
	out := make([]string, 0, len(templates))
	for _, template := range templates {
		matches := resourceTokenRE.FindAllStringSubmatch(template, -1)
		if len(matches) == 0 {
			out = append(out, replacer.Replace(template))
			continue
		}
		if len(matches) > 1 {
			return nil, fmt.Errorf("resource %q declares more than one resource placeholder", template)
		}
		for _, name := range resourceNames(m.ResourcesForStack(stack.Name), matches[0][1]) {
			expanded := strings.Replace(template, matches[0][0], name, 1)
			out = append(out, replacer.Replace(expanded))
		}
	}
	return out, nil
}

func resourceNames(resources []manifest.Resource, resourceType string) []string {
	names := make([]string, 0)
	for _, resource := range resources {
		if resource.Type == resourceType {
			names = append(names, resource.Name)
		}
	}
	return names
}
