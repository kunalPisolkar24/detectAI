package preflight

import (
	"context"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"

	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/manifest"
	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/values"
)

type AccountResolver interface {
	ResolveAccount(ctx context.Context, apiKey, region, accountID string) (string, string, error)
}

type Checker struct {
	Client AccountResolver
	Root   string
	// Sources loads values through the same resolver composition the
	// engine uses (env file + bindings). It is required: silently
	// downgrading to env-file-only would validate different credentials
	// than the run will use.
	Sources values.ValueSource
}

func credential(key string, vals values.Values) string {
	if shell := os.Getenv(key); shell != "" {
		return shell
	}
	return vals[key]
}

func isObservabilityStack(stack manifest.Stack) bool {
	return stack.IsObservability() || slices.Contains(stack.Tags, "observability")
}

func sameAccount(a, b string) bool {
	ai, aErr := strconv.Atoi(a)
	bi, bErr := strconv.Atoi(b)
	if aErr == nil && bErr == nil {
		return ai == bi
	}
	return a == b
}

func (c *Checker) Check(ctx context.Context, stacks []manifest.Stack, plane, account string) ([]string, error) {
	var notes []string
	for _, stack := range stacks {
		if !isObservabilityStack(stack) {
			continue
		}
		if c.Client == nil {
			return nil, fmt.Errorf("account resolver for New Relic is not wired")
		}
		if c.Sources == nil {
			return nil, fmt.Errorf("values source for preflight is not wired")
		}
		vals, err := c.Sources.Load(ctx, stack, values.LoadContext{Root: c.Root, Plane: plane, Account: account})
		if err != nil {
			return nil, fmt.Errorf("load values for stack %s: %w", stack.Name, err)
		}
		apiKey := credential("NEW_RELIC_API_KEY", vals)
		if apiKey == "" {
			return nil, fmt.Errorf("NEW_RELIC_API_KEY is required for stack %s", stack.Name)
		}
		if !strings.HasPrefix(apiKey, "NRAK-") {
			return nil, fmt.Errorf("NEW_RELIC_API_KEY for stack %s must be a New Relic user API key (NRAK-...)", stack.Name)
		}
		region := credential("NEW_RELIC_REGION", vals)
		if region != "" {
			switch strings.ToUpper(region) {
			case "US", "EU", "JP":
			default:
				return nil, fmt.Errorf("NEW_RELIC_REGION must be one of US, EU, JP, got %q", region)
			}
		}
		accountID := credential("NEW_RELIC_ACCOUNT_ID", vals)
		if accountID == "" {
			return nil, fmt.Errorf("NEW_RELIC_ACCOUNT_ID is required for stack %s", stack.Name)
		}
		if _, err := strconv.Atoi(accountID); err != nil {
			return nil, fmt.Errorf("NEW_RELIC_ACCOUNT_ID must be numeric, got %q", accountID)
		}
		resolvedID, accountName, err := c.Client.ResolveAccount(ctx, apiKey, region, accountID)
		if err != nil {
			return nil, fmt.Errorf("validate New Relic credentials for stack %s: %w", stack.Name, err)
		}
		if !sameAccount(accountID, resolvedID) {
			return nil, fmt.Errorf("NEW_RELIC_ACCOUNT_ID %s does not match the account resolved from the API key (%s)", accountID, resolvedID)
		}
		notes = append(notes, fmt.Sprintf("newrelic: account %s (%s)", resolvedID, accountName))
	}
	return notes, nil
}
