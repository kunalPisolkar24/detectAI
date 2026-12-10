package values

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"

	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/manifest"
)

var ErrMissingValues = errors.New("values file is missing")

type Values map[string]string

type LoadContext struct {
	Root    string
	Plane   string
	Account string
}

type ValueSource interface {
	Load(ctx context.Context, stack manifest.Stack, lc LoadContext) (Values, error)
}

type SourceFunc func(ctx context.Context, stack manifest.Stack, lc LoadContext) (Values, error)

func (f SourceFunc) Load(ctx context.Context, stack manifest.Stack, lc LoadContext) (Values, error) {
	return f(ctx, stack, lc)
}

type Resolver struct {
	Sources []ValueSource
}

// Load implements ValueSource by delegating to Resolve.
func (r *Resolver) Load(ctx context.Context, stack manifest.Stack, lc LoadContext) (Values, error) {
	return r.Resolve(ctx, stack, lc)
}

func (r *Resolver) Resolve(ctx context.Context, stack manifest.Stack, lc LoadContext) (Values, error) {
	merged := Values{}
	for _, source := range r.Sources {
		values, err := source.Load(ctx, stack, lc)
		if err != nil {
			return nil, err
		}
		for key, value := range values {
			// An empty value from a later source must not shadow a real
			// value from an earlier one.
			if value == "" {
				if existing, present := merged[key]; present && existing != "" {
					continue
				}
			}
			merged[key] = value
		}
	}
	return merged, nil
}

func Fingerprint(value string) string {
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:])[:12]
}

func Describe(key, value string) string {
	return fmt.Sprintf("%s *** (%d chars, hidden)", key, len(value))
}
