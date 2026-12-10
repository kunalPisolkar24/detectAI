package inject

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/manifest"
	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/values"
)

func appendLedgers(
	env map[string]string,
	m *manifest.Manifest,
	stack manifest.Stack,
	vals values.Values,
	plane string,
	complete bool,
) error {
	for _, resourceType := range slices.Sorted(maps.Keys(m.Schema.Resources)) {
		schema := m.Schema.Resources[resourceType]
		if schema.TFVar == "" {
			continue
		}
		var payload any
		if schema.TFVarShape == "values" {
			valuesPayload, err := valueMap(m, stack, vals, plane, resourceType, complete)
			if err != nil {
				return err
			}
			payload = valuesPayload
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
		maps.Copy(attributes, resource.Attributes)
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
	complete bool,
) (map[string]string, error) {
	result := map[string]string{}
	var missing []string
	for _, resource := range manifest.ResourcesForPlane(m, m.ResourcesForStack(stack.Name), plane) {
		if resource.Type != resourceType {
			continue
		}
		required, optional, err := manifest.ResourceKeys(resource)
		if err != nil {
			return nil, fmt.Errorf("stack %s: %w", stack.Name, err)
		}
		for _, key := range required {
			if value, present := vals[key]; present && value != "" {
				result[key] = value
			} else {
				missing = append(missing, fmt.Sprintf("%s (resource %s)", key, resource.Name))
			}
		}
		for _, key := range optional {
			if value, present := vals[key]; present && value != "" {
				result[key] = value
			}
		}
	}
	if complete && len(missing) > 0 {
		slices.Sort(missing)
		return nil, fmt.Errorf("stack %s: missing or empty required values: %s — set them in the stack values file or declare them in optional_keys", stack.Name, strings.Join(missing, ", "))
	}
	return result, nil
}
