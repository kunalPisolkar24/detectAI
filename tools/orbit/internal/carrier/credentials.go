package carrier

import (
	"context"

	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/manifest"
)

type Credentials interface {
	For(ctx context.Context, plane string, stack manifest.Stack) (map[string]string, error)
}

type Basic struct{}

func (Basic) For(_ context.Context, plane string, _ manifest.Stack) (map[string]string, error) {
	return FlociCredentials(plane), nil
}

func FlociCredentials(plane string) map[string]string {
	if plane != "floci" {
		return nil
	}
	return map[string]string{
		"AWS_ACCESS_KEY_ID":     "test",
		"AWS_SECRET_ACCESS_KEY": "test",
		"AWS_SESSION_TOKEN":     "",
	}
}
