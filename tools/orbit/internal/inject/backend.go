package inject

import (
	"fmt"

	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/driver"
	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/manifest"
)

func backendFor(m *manifest.Manifest, stack manifest.Stack, plane, account string) driver.Backend {
	region := stack.Region
	if region == "" {
		region = m.Defaults.Region
	}
	key := fmt.Sprintf("%s/terraform.tfstate", stack.Slug)
	if endpoint := m.Planes[plane].Endpoint; endpoint != "" {
		key = fmt.Sprintf("%s/%s/terraform.tfstate", stack.Slug, plane)
	}
	return driver.Backend{
		Bucket:   fmt.Sprintf("detectai-%s-tfstate-%s", stack.Slug, account),
		Key:      key,
		Region:   region,
		Endpoint: m.Planes[plane].Endpoint,
	}
}
