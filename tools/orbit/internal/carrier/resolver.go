package carrier

import (
	"context"
	"fmt"
	"slices"
	"strings"
)

const defaultAccountID = "000000000000"

type Resolver struct {
	STS STSAPI
	// Planes, when set, is the manifest's declared plane list; resolving
	// any other plane is an error rather than a silent fake account.
	Planes []string
}

func (r *Resolver) Resolve(ctx context.Context, plane string) (string, error) {
	if len(r.Planes) > 0 && !slices.Contains(r.Planes, plane) {
		return "", fmt.Errorf("unknown plane %q (known: %s)", plane, strings.Join(r.Planes, ", "))
	}
	switch plane {
	case "aws":
		identity, err := ResolveIdentity(ctx, r.STS)
		if err != nil {
			return "", err
		}
		return identity.AccountID, nil
	case "floci", "dev":
		return defaultAccountID, nil
	default:
		return "", fmt.Errorf("unknown plane %q", plane)
	}
}
