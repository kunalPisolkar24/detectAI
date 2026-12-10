package carrier

import (
	"context"
	"fmt"
	"net/http"
	"regexp"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/iam"
	"github.com/aws/aws-sdk-go-v2/service/sts"

	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/manifest"
)

const sessionDuration = 12 * 60 * 60

var (
	userARNRE = regexp.MustCompile(`^arn:aws:iam::[0-9]{12}:user/(.+)$`)
	tokenRE   = regexp.MustCompile(`^[0-9]{6}$`)
)

type AssumeRoleAPI interface {
	AssumeRole(ctx context.Context, params *sts.AssumeRoleInput, optFns ...func(*sts.Options)) (*sts.AssumeRoleOutput, error)
}

type Assumer struct {
	Identity STSAPI
	STS      AssumeRoleAPI
	IAM      IAMAPI
	Manifest *manifest.Manifest
	Cache    Cache
	IAMFor   func(plane string) IAMAPI
	STSFor   func(plane string) AssumeRoleAPI

	account   string
	principal string
}

func (a *Assumer) iamFor(plane string) IAMAPI {
	if a.IAMFor != nil {
		return a.IAMFor(plane)
	}
	switch plane {
	case "aws":
		return a.IAM
	case "floci":
		return a.emulatorIAM()
	}
	return nil
}

func (a *Assumer) stsFor(plane string) AssumeRoleAPI {
	if a.STSFor != nil {
		return a.STSFor(plane)
	}
	switch plane {
	case "aws":
		return a.STS
	case "floci":
		return a.emulatorSTS()
	}
	return nil
}

func (a *Assumer) planeEndpoint(plane string) string {
	if a.Manifest == nil {
		return ""
	}
	return a.Manifest.Planes[plane].Endpoint
}

func (a *Assumer) emulatorRegion() string {
	if a.Manifest != nil && a.Manifest.Defaults.Region != "" {
		return a.Manifest.Defaults.Region
	}
	return "ap-southeast-2"
}

func (a *Assumer) emulatorIAM() IAMAPI {
	endpoint := a.planeEndpoint("floci")
	if endpoint == "" {
		return nil
	}
	cfg := aws.Config{
		Region:      a.emulatorRegion(),
		Credentials: credentials.NewStaticCredentialsProvider("test", "test", ""),
	}
	return iam.NewFromConfig(cfg, func(o *iam.Options) {
		o.BaseEndpoint = aws.String(endpoint)
	})
}

func (a *Assumer) emulatorSTS() AssumeRoleAPI {
	endpoint := a.planeEndpoint("floci")
	if endpoint == "" {
		return nil
	}
	cfg := aws.Config{
		Region:      a.emulatorRegion(),
		Credentials: credentials.NewStaticCredentialsProvider("test", "test", ""),
	}
	return sts.NewFromConfig(cfg, func(o *sts.Options) {
		o.BaseEndpoint = aws.String(endpoint)
	})
}

func probeEndpoint(ctx context.Context, endpoint string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint+"/", nil)
	if err != nil {
		return fmt.Errorf("invalid emulator endpoint %s: %w", endpoint, err)
	}
	resp, err := (&http.Client{Timeout: 2 * time.Second}).Do(req)
	if err != nil {
		return fmt.Errorf("emulator unreachable at %s (docker start floci)", endpoint)
	}
	defer resp.Body.Close()
	return nil
}

func (a *Assumer) Check(ctx context.Context, stacks []manifest.Stack, plane string) (string, string, bool, error) {
	if plane != "aws" {
		return defaultAccountID, "", false, nil
	}
	identity, err := ResolveIdentity(ctx, a.Identity)
	if err != nil {
		return "", "", false, err
	}
	a.account = identity.AccountID
	a.principal = identity.ARN
	serial, err := mfaSerialFor(identity)
	if err != nil {
		return "", "", false, err
	}
	for _, stack := range stacks {
		if stack.SeederRole == "" {
			continue
		}
		if _, ok := a.Cache.Load(roleARN(identity.AccountID, stack.SeederRole)); !ok {
			return identity.AccountID, serial, true, nil
		}
	}
	return identity.AccountID, serial, false, nil
}

func (a *Assumer) Prepare(ctx context.Context, stacks []manifest.Stack, plane, account, serial, token string) error {
	switch plane {
	case "floci":
		return a.prepareFloci(ctx, stacks, account)
	case "aws":
		a.account = account

		seen := map[string]bool{}
		for _, stack := range stacks {
			if stack.SeederRole == "" {
				continue
			}
			arn := roleARN(account, stack.SeederRole)
			if seen[arn] {
				continue
			}
			seen[arn] = true
			if err := a.converge(ctx, stack, account); err != nil {
				return err
			}
			if _, ok := a.Cache.Load(arn); ok {
				continue
			}
			if !tokenRE.MatchString(token) {
				return fmt.Errorf("%q is not a 6-digit MFA code", token)
			}
			if err := a.assumeFor(ctx, "aws", arn, stack, serial, token); err != nil {
				return err
			}
		}
	}
	return nil
}

func (a *Assumer) prepareFloci(ctx context.Context, stacks []manifest.Stack, account string) error {
	a.account = account
	if endpoint := a.planeEndpoint("floci"); endpoint != "" {
		if err := probeEndpoint(ctx, endpoint); err != nil {
			return err
		}
	}
	principal := "arn:aws:iam::" + account + ":root"
	seen := map[string]bool{}
	for _, stack := range stacks {
		if stack.SeederRole == "" {
			continue
		}
		arn := roleARN(account, stack.SeederRole)
		if seen[arn] {
			continue
		}
		seen[arn] = true
		if err := a.convergeWith(ctx, a.iamFor("floci"), principal, stack, account); err != nil {
			return err
		}
		if _, ok := a.Cache.Load(arn); ok {
			continue
		}
		if err := a.assumeFor(ctx, "floci", arn, stack, "", ""); err != nil {
			return err
		}
	}
	return nil
}

func (a *Assumer) Clear(_ context.Context, stacks []manifest.Stack, plane, account string) ([]string, error) {
	if plane != "aws" && plane != "floci" {
		return []string{fmt.Sprintf("note: no carrier sessions on plane %q", plane)}, nil
	}
	seen := map[string]bool{}
	var notes []string
	for _, stack := range stacks {
		if stack.SeederRole == "" {
			continue
		}
		arn := roleARN(account, stack.SeederRole)
		if seen[arn] {
			continue
		}
		seen[arn] = true
		if err := a.Cache.Clear(arn); err != nil {
			return nil, err
		}
		notes = append(notes, fmt.Sprintf("cleared cached session for %s; the next run will re-authenticate", stack.SeederRole))
	}
	if len(notes) == 0 {
		notes = append(notes, "note: no cached carrier sessions to clear")
	}
	return notes, nil
}

func (a *Assumer) Refresh(ctx context.Context, stacks []manifest.Stack, plane, account, serial, token string) ([]string, error) {
	notes, err := a.Clear(ctx, stacks, plane, account)
	if err != nil {
		return nil, err
	}
	if plane != "aws" && plane != "floci" {
		return notes, nil
	}
	if err := a.Prepare(ctx, stacks, plane, account, serial, token); err != nil {
		return notes, err
	}
	seen := map[string]bool{}
	for _, stack := range stacks {
		if stack.SeederRole == "" || seen[stack.SeederRole] {
			continue
		}
		seen[stack.SeederRole] = true
		notes = append(notes, fmt.Sprintf("refreshed session for %s", stack.SeederRole))
	}
	return notes, nil
}

func (a *Assumer) SeederStatus(_, account string, stack manifest.Stack) (string, bool) {
	if stack.SeederRole == "" {
		return "", false
	}
	_, ok := a.Cache.Load(roleARN(account, stack.SeederRole))
	return stack.SeederRole, ok
}

func (a *Assumer) DropSeeder(ctx context.Context, plane, account string, stack manifest.Stack) ([]string, error) {
	if stack.SeederRole == "" {
		return []string{fmt.Sprintf("note: stack %s has no seeder role to drop", stack.Name)}, nil
	}
	client := a.iamFor(plane)
	if client == nil {
		if plane == "aws" {
			return nil, fmt.Errorf("IAM client is not configured; cannot drop seeder role %s", stack.SeederRole)
		}
		return []string{fmt.Sprintf("note: seeder role %s is not dropped on plane %q", stack.SeederRole, plane)}, nil
	}
	if err := (Converger{IAM: client}).Drop(ctx, stack.SeederRole); err != nil {
		return nil, err
	}
	if err := a.Cache.Clear(roleARN(account, stack.SeederRole)); err != nil {
		return nil, err
	}
	return []string{fmt.Sprintf("dropped seeder role %s", stack.SeederRole)}, nil
}

func (a *Assumer) For(_ context.Context, plane string, stack manifest.Stack) (map[string]string, error) {
	if stack.SeederRole == "" || plane == "dev" {
		return FlociCredentials(plane), nil
	}
	arn := roleARN(a.account, stack.SeederRole)
	session, ok := a.Cache.Load(arn)
	if !ok {
		return nil, fmt.Errorf("no valid session for %s — run again to re-authenticate", arn)
	}
	return map[string]string{
		"AWS_ACCESS_KEY_ID":     session.AccessKeyID,
		"AWS_SECRET_ACCESS_KEY": session.SecretAccessKey,
		"AWS_SESSION_TOKEN":     session.SessionToken,
	}, nil
}

func (a *Assumer) converge(ctx context.Context, stack manifest.Stack, account string) error {
	return a.convergeWith(ctx, a.iamFor("aws"), a.principal, stack, account)
}

func (a *Assumer) convergeWith(ctx context.Context, client IAMAPI, principal string, stack manifest.Stack, account string) error {
	if client == nil || a.Manifest == nil || principal == "" {
		return nil
	}
	region := a.Manifest.Defaults.Region
	if stack.Region != "" {
		region = stack.Region
	}
	policy, err := BuildPolicy(a.Manifest, stack, account, region)
	if err != nil {
		return err
	}
	return Converger{IAM: client}.Converge(ctx, stack.SeederRole, principal, policy)
}

func (a *Assumer) assumeFor(ctx context.Context, plane, arn string, stack manifest.Stack, serial, token string) error {
	client := a.stsFor(plane)
	if client == nil {
		return fmt.Errorf("STS client is not configured; cannot assume %s", arn)
	}
	input := &sts.AssumeRoleInput{
		RoleArn:         aws.String(arn),
		RoleSessionName: aws.String("orbit-" + stack.Slug),
		DurationSeconds: aws.Int32(sessionDuration),
	}
	if serial != "" {
		input.SerialNumber = aws.String(serial)
	}
	if token != "" {
		input.TokenCode = aws.String(token)
	}
	output, err := client.AssumeRole(ctx, input)
	if err != nil {
		return fmt.Errorf("assume %s: %w", arn, err)
	}
	if output == nil || output.Credentials == nil {
		return fmt.Errorf("assume %s: response has no credentials", arn)
	}
	creds := output.Credentials
	if creds.AccessKeyId == nil || creds.SecretAccessKey == nil || creds.SessionToken == nil {
		return fmt.Errorf("assume %s: response has an incomplete credential triplet", arn)
	}
	expiresAt := time.Now().UTC().Add(sessionDuration * time.Second)
	if creds.Expiration != nil {
		expiresAt = *creds.Expiration
	}
	return a.Cache.Save(Session{
		RoleARN:         arn,
		AccessKeyID:     *creds.AccessKeyId,
		SecretAccessKey: *creds.SecretAccessKey,
		SessionToken:    *creds.SessionToken,
		ExpiresAt:       expiresAt,
	})
}

func mfaSerialFor(identity Identity) (string, error) {
	match := userARNRE.FindStringSubmatch(identity.ARN)
	if match == nil {
		return "", fmt.Errorf(
			"cannot derive an MFA device from %q; run orbit under personal IAM user credentials",
			identity.ARN,
		)
	}
	return fmt.Sprintf("arn:aws:iam::%s:mfa/%s", identity.AccountID, match[1]), nil
}

func roleARN(account, name string) string {
	return fmt.Sprintf("arn:aws:iam::%s:role/%s", account, name)
}
