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
	if output == nil {
		return Identity{}, fmt.Errorf("the get-caller-identity response is empty")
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
	if !accountRE.MatchString(identity.AccountID) {
		return Identity{}, fmt.Errorf("the get-caller-identity account %q is not a 12-digit account id", identity.AccountID)
	}
	if arnAccount := arnAccountID(identity.ARN); arnAccount != "" && arnAccount != identity.AccountID {
		return Identity{}, fmt.Errorf("identity account %s does not match ARN account %s (%s)", identity.AccountID, arnAccount, identity.ARN)
	}
	if strings.HasSuffix(identity.ARN, ":root") {
		return Identity{}, fmt.Errorf("the ambient AWS identity is the account root (%s); use an IAM user or role", identity.ARN)
	}
	if isSeederSession(identity.ARN) {
		return Identity{}, fmt.Errorf(
			"the ambient AWS identity is already a seeder session (%s); unset the exported AWS session variables and rerun",
			identity.ARN,
		)
	}
	return identity, nil
}

func arnAccountID(arn string) string {
	parts := strings.Split(arn, ":")
	if len(parts) < 5 {
		return ""
	}
	return parts[4]
}

// isSeederSession reports whether an assumed-role ARN's role name ends in
// -seeder (orbit's seeder roles are named <project>-<slug>-seeder).
func isSeederSession(arn string) bool {
	idx := strings.Index(arn, ":assumed-role/")
	if idx < 0 {
		return false
	}
	rest := arn[idx+len(":assumed-role/"):]
	roleName, _, _ := strings.Cut(rest, "/")
	return strings.HasSuffix(roleName, "-seeder")
}
