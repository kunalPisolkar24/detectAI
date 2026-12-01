package carrier

import "context"

const defaultAccountID = "000000000000"

type Resolver struct {
	STS STSAPI
}

func (r *Resolver) Resolve(ctx context.Context, plane string) (string, error) {
	if plane != "aws" {
		return defaultAccountID, nil
	}
	identity, err := ResolveIdentity(ctx, r.STS)
	if err != nil {
		return "", err
	}
	return identity.AccountID, nil
}
