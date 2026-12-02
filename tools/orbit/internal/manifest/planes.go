package manifest

import "slices"

func ResourcesForPlane(m *Manifest, stack Stack, plane string) []Resource {
	supported := make([]Resource, 0, len(stack.Resources))
	for _, resource := range stack.Resources {
		schema, known := m.Schema.Resources[resource.Type]
		if !known || len(schema.Planes) == 0 || slices.Contains(schema.Planes, plane) {
			supported = append(supported, resource)
		}
	}
	return supported
}
