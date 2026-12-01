package outputs

import (
	"context"

	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/manifest"
)

type Provider interface {
	Lookup(ctx context.Context, plane, stack, output, item string) (string, bool, error)
}

type Static struct {
	Manifest *manifest.Manifest
}

func (s Static) Lookup(_ context.Context, plane, _, output, item string) (string, bool, error) {
	planeConfig, ok := s.Manifest.Planes[plane]
	if !ok {
		return "", false, nil
	}
	values, ok := planeConfig.Outputs[output]
	if !ok {
		return "", false, nil
	}
	value, ok := values[item]
	if !ok {
		return "", false, nil
	}
	return value, true, nil
}

type Chain []Provider

func (c Chain) Lookup(ctx context.Context, plane, stack, output, item string) (string, bool, error) {
	for _, provider := range c {
		value, found, err := provider.Lookup(ctx, plane, stack, output, item)
		if err != nil || found {
			return value, found, err
		}
	}
	return "", false, nil
}
