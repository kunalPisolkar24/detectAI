package manifest

import "slices"

func ResourcesForPlane(m *Manifest, resources []Resource, plane string) []Resource {
	supported := make([]Resource, 0, len(resources))
	for _, resource := range resources {
		schema, known := m.Schema.Resources[resource.Type]
		if !known || len(schema.Planes) == 0 || slices.Contains(schema.Planes, plane) {
			supported = append(supported, resource)
		}
	}
	return supported
}
