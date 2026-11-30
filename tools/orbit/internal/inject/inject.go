package inject

import (
	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/driver"
	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/manifest"
	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/values"
)

type Result struct {
	Env     map[string]string
	Backend driver.Backend
}

func Build(m *manifest.Manifest, stack manifest.Stack, vals values.Values, plane, account string) (Result, error) {
	env := map[string]string{}
	applyRules(env, m.Defaults.Inject, m, stack, vals, plane)
	applyRules(env, stack.Inject, m, stack, vals, plane)
	if err := appendLedgers(env, m, stack, vals, plane); err != nil {
		return Result{}, err
	}
	return Result{Env: env, Backend: backendFor(m, stack, plane, account)}, nil
}
