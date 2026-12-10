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
	return BuildWithCompleteness(m, stack, vals, plane, account, true)
}

// BuildBackendOnly builds the env/backend for state inspection paths
// (status, backup, restore) that intentionally run without loaded values:
// required-key completeness is not enforced there.
func BuildBackendOnly(m *manifest.Manifest, stack manifest.Stack, vals values.Values, plane, account string) (Result, error) {
	return BuildWithCompleteness(m, stack, vals, plane, account, false)
}

func BuildWithCompleteness(m *manifest.Manifest, stack manifest.Stack, vals values.Values, plane, account string, complete bool) (Result, error) {
	env := map[string]string{}
	// Strict (complete) builds fail loudly on unresolved rules instead of
	// silently omitting the variable. Backend-only builds run without
	// loaded values by design, so they stay lenient like completeness.
	if err := applyRules(env, stack.Inject, m, stack, vals, plane, complete); err != nil {
		return Result{}, err
	}
	if err := appendLedgers(env, m, stack, vals, plane, complete); err != nil {
		return Result{}, err
	}
	return Result{Env: env, Backend: driver.BackendFor(m, stack, plane, account)}, nil
}
