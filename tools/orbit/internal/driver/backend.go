package driver

import (
	"fmt"

	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/manifest"
)

func BucketName(project, slug, account string) string {
	return fmt.Sprintf("%s-%s-tfstate-%s", project, slug, account)
}

func BackendFor(m *manifest.Manifest, stack manifest.Stack, plane, account string) Backend {
	region := stack.Region
	if region == "" {
		region = m.Defaults.Region
	}
	key := fmt.Sprintf("%s/terraform.tfstate", stack.Slug)
	if endpoint := m.Planes[plane].Endpoint; endpoint != "" {
		key = fmt.Sprintf("%s/%s/terraform.tfstate", stack.Slug, plane)
	}
	return Backend{
		Bucket:   BucketName(m.Project, stack.Slug, account),
		Key:      key,
		Region:   region,
		Endpoint: m.Planes[plane].Endpoint,
	}
}
