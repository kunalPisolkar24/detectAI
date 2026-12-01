package carrier_test

import (
	"context"

	"github.com/aws/aws-sdk-go-v2/service/sts"
)

type fakeSTS struct {
	account string
	arn     string
	err     error
	calls   int
}

func (f *fakeSTS) GetCallerIdentity(_ context.Context, _ *sts.GetCallerIdentityInput, _ ...func(*sts.Options)) (*sts.GetCallerIdentityOutput, error) {
	f.calls++
	if f.err != nil {
		return nil, f.err
	}
	output := &sts.GetCallerIdentityOutput{}
	if f.account != "" {
		output.Account = &f.account
	}
	if f.arn != "" {
		output.Arn = &f.arn
	}
	return output, nil
}
