package inject

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"

	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/manifest"
	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/values"
)

func appendLedgers(
	env map[string]string,
	m *manifest.Manifest,
	stack manifest.Stack,
	vals values.Values,
	plane string,
) error {
	for _, resourceType := range slices.Sorted(maps.Keys(m.Schema.Resources)) {
		schema := m.Schema.Resources[resourceType]
		if schema.TFVar == "" {
			continue
		}
		var payload any
		if schema.TFVarShape == "values" {
			payload = valueMap(m, stack, vals, plane, resourceType)
		} else {
			payload = ledgerMap(m, stack, plane, resourceType)
		}
		encoded, err := json.Marshal(payload)
		if err != nil {
			return fmt.Errorf("resource type %s: %w", resourceType, err)
		}
		env["TF_VAR_"+schema.TFVar] = string(encoded)
	}
	return nil
}

func ledgerMap(m *manifest.Manifest, stack manifest.Stack, plane, resourceType string) map[string]map[string]any {
	ledger := map[string]map[string]any{}
	for _, resource := range manifest.ResourcesForPlane(m, m.ResourcesForStack(stack.Name), plane) {
		if resource.Type != resourceType {
			continue
		}
		attributes := make(map[string]any, len(resource.Attributes)+1)
		for key, value := range resource.Attributes {
			attributes[key] = value
		}
		attributes["name"] = resource.Name
		ledger[resource.Name] = attributes
	}
	return ledger
}

func valueMap(
	m *manifest.Manifest,
	stack manifest.Stack,
	vals values.Values,
	plane, resourceType string,
) map[string]string {
	result := map[string]string{}
	for _, resource := range manifest.ResourcesForPlane(m, m.ResourcesForStack(stack.Name), plane) {
		if resource.Type != resourceType {
			continue
		}
		raw, ok := resource.Attributes["keys"]
		if !ok {
			continue
		}
		keys, ok := raw.([]any)
		if !ok {
			continue
		}
		for _, item := range keys {
			key, ok := item.(string)
			if !ok {
				continue
			}
			if value, present := vals[key]; present && value != "" {
				result[key] = value
			}
		}
	}
	return result
}
