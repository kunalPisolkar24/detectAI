package outputs

import "context"

type Provider interface {
	Lookup(ctx context.Context, plane, account, stack, output, item string) (string, bool, error)
}

type Chain []Provider

func (c Chain) Lookup(ctx context.Context, plane, account, stack, output, item string) (string, bool, error) {
	for _, provider := range c {
		value, found, err := provider.Lookup(ctx, plane, account, stack, output, item)
		if err != nil || (found && value != "") {
			return value, found, err
		}
	}
	return "", false, nil
}
