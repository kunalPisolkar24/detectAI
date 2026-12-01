package carrier

import (
	"context"
	"fmt"
	"strings"

	"github.com/aws/aws-sdk-go-v2/service/sts"
)

type Identity struct {
	AccountID string
	ARN       string
}

type STSAPI interface {
	GetCallerIdentity(ctx context.Context, params *sts.GetCallerIdentityInput, optFns ...func(*sts.Options)) (*sts.GetCallerIdentityOutput, error)
}

func ResolveIdentity(ctx context.Context, client STSAPI) (Identity, error) {
	if client == nil {
		return Identity{}, fmt.Errorf("no STS client is configured")
	}
	output, err := client.GetCallerIdentity(ctx, &sts.GetCallerIdentityInput{})
	if err != nil {
		return Identity{}, fmt.Errorf("resolve AWS identity: %w", err)
	}
	identity := Identity{}
	if output.Account != nil {
		identity.AccountID = *output.Account
	}
	if output.Arn != nil {
		identity.ARN = *output.Arn
	}
	if identity.AccountID == "" || identity.ARN == "" {
		return Identity{}, fmt.Errorf("the get-caller-identity response lacks an account or ARN")
	}
	if strings.HasSuffix(identity.ARN, ":root") {
		return Identity{}, fmt.Errorf("the ambient AWS identity is the account root (%s); use an IAM user or role", identity.ARN)
	}
	if strings.Contains(identity.ARN, ":assumed-role/") && strings.Contains(identity.ARN, "-seeder/") {
		return Identity{}, fmt.Errorf(
			"the ambient AWS identity is already a seeder session (%s); unset the exported AWS session variables and rerun",
			identity.ARN,
		)
	}
	return identity, nil
}
