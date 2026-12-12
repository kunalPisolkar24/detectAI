package carrier

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/driver"
	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/manifest"
)

var resourceTokenRE = regexp.MustCompile(`\$\{resources:([a-z_][a-z0-9_]*)\}`)
var accountRE = regexp.MustCompile(`^[0-9]{12}$`)
var regionNameRE = regexp.MustCompile(`^[a-z]{2}-[a-z]+-[0-9]+$`)

func BuildPolicy(m *manifest.Manifest, stack manifest.Stack, account, region string) (map[string]any, error) {
	if !accountRE.MatchString(account) {
		return nil, fmt.Errorf("invalid AWS account %q (expected 12 digits)", account)
	}
	if !regionNameRE.MatchString(region) {
		return nil, fmt.Errorf("invalid AWS region %q", region)
	}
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
	seenSids := map[string]bool{}
	for _, statement := range statements {
		if seenSids[statement.Sid] {
			return nil, fmt.Errorf("duplicate statement id %q across merged policies for stack %s", statement.Sid, stack.Name)
		}
		seenSids[statement.Sid] = true
		for _, action := range statement.Actions {
			if action == "*" || strings.HasSuffix(action, ":*") {
				return nil, fmt.Errorf("statement %s action %q is an unrestricted wildcard; refusing to build a seeder policy with it", statement.Sid, action)
			}
		}
		resources, err := expandResources(m, stack, statement.Resources, account, region)
		if err != nil {
			return nil, err
		}
		if len(resources) == 0 {
			// Known type with no resources in this stack: shared policies
			// legitimately narrow per stack. Unknown types error in
			// expandResources instead of reaching here silently.
			continue
		}
		for _, resource := range resources {
			if resource == "*" && statement.Sid != "DescribeSsmParameters" {
				return nil, fmt.Errorf("statement %s resource \"*\" is unrestricted; refusing to build a seeder policy with it", statement.Sid)
			}
		}
		built = append(built, map[string]any{
			"Sid":      statement.Sid,
			"Effect":   "Allow",
			"Action":   append([]string{}, statement.Actions...),
			"Resource": resources,
		})
	}
	if len(built) == 0 {
		return nil, fmt.Errorf("policy for stack %s expands to no statements", stack.Name)
	}
	return map[string]any{"Version": "2012-10-17", "Statement": built}, nil
}

func expandResources(m *manifest.Manifest, stack manifest.Stack, templates []string, account, region string) ([]string, error) {
	replacer := strings.NewReplacer(
		"${account}", account,
		"${region}", region,
		"${slug}", stack.Slug,
		"${project}", m.Project,
		"${bucket}", driver.BucketName(m.Project, stack.Slug, account),
	)
	out := make([]string, 0, len(templates))
	for _, template := range templates {
		matches := resourceTokenRE.FindAllStringSubmatch(template, -1)
		if len(matches) == 0 {
			expanded := replacer.Replace(template)
			if strings.Contains(expanded, "${") {
				return nil, fmt.Errorf("resource %q contains an unknown or malformed placeholder %q", template, expanded[strings.Index(expanded, "${"):])
			}
			out = append(out, expanded)
			continue
		}
		if len(matches) > 1 {
			return nil, fmt.Errorf("resource %q declares more than one resource placeholder", template)
		}
		if _, known := m.Schema.Resources[matches[0][1]]; !known {
			return nil, fmt.Errorf("resource %q references unknown resource type %q", template, matches[0][1])
		}
		for _, name := range resourceNames(m.ResourcesForStack(stack.Name), matches[0][1]) {
			expanded := replacer.Replace(strings.Replace(template, matches[0][0], name, 1))
			if strings.Contains(expanded, "${") {
				return nil, fmt.Errorf("resource %q contains an unknown or malformed placeholder %q", template, expanded[strings.Index(expanded, "${"):])
			}
			out = append(out, expanded)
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
