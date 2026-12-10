package inject

import (
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/manifest"
	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/values"
)

func applyRules(
	env map[string]string,
	rules []manifest.InjectRule,
	m *manifest.Manifest,
	stack manifest.Stack,
	vals values.Values,
	plane string,
) {
	for _, rule := range rules {
		if len(rule.Planes) > 0 && !slices.Contains(rule.Planes, plane) {
			continue
		}
		raw, ok := resolveSource(rule, m, stack, vals, plane)
		if !ok {
			if rule.Default == nil {
				continue
			}
			raw = scalar(rule.Default)
		}
		env[rule.Var] = formatValue(rule.Format, raw)
	}
}

func resolveSource(
	rule manifest.InjectRule,
	m *manifest.Manifest,
	stack manifest.Stack,
	vals values.Values,
	plane string,
) (string, bool) {
	switch {
	case rule.Value != nil:
		return scalar(rule.Value), true
	case rule.Values != "":
		value, ok := vals[rule.Values]
		// A present-but-empty value counts as unresolved so a rule
		// default (or a later overriding rule) is not shadowed by "".
		return value, ok && value != ""
	case rule.Manifest == "region":
		if stack.Region != "" {
			return stack.Region, true
		}
		return m.Defaults.Region, m.Defaults.Region != ""
	case rule.Manifest == "slug":
		return stack.Slug, stack.Slug != ""
	case rule.Manifest == "recovery_window":
		return strconv.Itoa(stack.RecoveryWindow), true
	case rule.Manifest == "plane_endpoint":
		endpoint := m.Planes[plane].Endpoint
		return endpoint, endpoint != ""
	}
	return "", false
}

func scalar(value any) string {
	return fmt.Sprint(value)
}

func formatValue(format, raw string) string {
	switch format {
	case "json":
		encoded, _ := json.Marshal(raw)
		return string(encoded)
	case "csv_json":
		items := []string{}
		for part := range strings.SplitSeq(raw, ",") {
			part = strings.TrimSpace(part)
			if part != "" {
				items = append(items, part)
			}
		}
		encoded, _ := json.Marshal(items)
		return string(encoded)
	default:
		return raw
	}
}
