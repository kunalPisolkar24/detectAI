package carrier

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/aws/retry"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/iam"
	"github.com/aws/aws-sdk-go-v2/service/sts"
	"github.com/aws/smithy-go"

	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/manifest"
)

const sessionDuration = 12 * 60 * 60

var (
	userARNRE = regexp.MustCompile(`^arn:([^:]+):iam::[0-9]{12}:user/(?:.*/)?([^/]+)$`)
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

func (a *Assumer) emulatorConfig() aws.Config {
	return aws.Config{
		Region:      a.emulatorRegion(),
		Credentials: credentials.NewStaticCredentialsProvider("test", "test", ""),
		HTTPClient:  &http.Client{Timeout: 15 * time.Second},
		Retryer: func() aws.Retryer {
			return retry.NewStandard(func(o *retry.StandardOptions) {
				o.MaxAttempts = 2
			})
		},
	}
}

func (a *Assumer) emulatorIAM() IAMAPI {
	endpoint := a.planeEndpoint("floci")
	if endpoint == "" {
		return nil
	}
	cfg := a.emulatorConfig()
	return iam.NewFromConfig(cfg, func(o *iam.Options) {
		o.BaseEndpoint = aws.String(endpoint)
	})
}

func (a *Assumer) emulatorSTS() AssumeRoleAPI {
	endpoint := a.planeEndpoint("floci")
	if endpoint == "" {
		return nil
	}
	cfg := a.emulatorConfig()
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
		return fmt.Errorf("emulator unreachable at %s (docker start floci): %w", endpoint, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 500 {
		return fmt.Errorf("emulator at %s returned unexpected HTTP %s (not a healthy emulator?)", endpoint, resp.Status)
	}
	return nil
}

func (a *Assumer) Check(ctx context.Context, stacks []manifest.Stack, plane string) (string, string, bool, error) {
	switch plane {
	case "aws":
	case "floci", "dev":
		a.account = defaultAccountID
		a.principal = ""
		a.Cache.Principal = ""
		return defaultAccountID, "", false, nil
	default:
		return "", "", false, fmt.Errorf("unknown plane %q (carrier supports aws, floci, dev)", plane)
	}
	identity, err := ResolveIdentity(ctx, a.Identity)
	if err != nil {
		return "", "", false, err
	}
	a.account = identity.AccountID
	a.principal = identity.ARN
	a.Cache.Principal = identity.ARN
	// Derive the MFA serial lazily: only a cache miss on a role-ful stack
	// needs a token, and operators on SSO/assumed-role identities with
	// warm caches (or no seeder roles) must not fail here.
	needsToken := false
	for _, stack := range stacks {
		if stack.SeederRole == "" {
			continue
		}
		if _, ok := a.Cache.Load(roleARN(identity.AccountID, stack.SeederRole)); !ok {
			needsToken = true
			break
		}
	}
	if !needsToken {
		return identity.AccountID, "", false, nil
	}
	serial, err := mfaSerialFor(identity)
	if err != nil {
		return "", "", false, err
	}
	return identity.AccountID, serial, true, nil
}

func (a *Assumer) Prepare(ctx context.Context, stacks []manifest.Stack, plane, account, serial, token string) error {
	switch plane {
	case "dev":
		return nil
	case "floci":
		return a.prepareFloci(ctx, stacks, account)
	case "aws":
		a.account = account

		type pending struct {
			stack manifest.Stack
			arn   string
		}
		seen := map[string]bool{}
		var misses []pending
		for _, stack := range stacks {
			if stack.SeederRole == "" {
				continue
			}
			arn := roleARN(account, stack.SeederRole)
			if seen[arn] {
				continue
			}
			seen[arn] = true
			if _, ok := a.Cache.Load(arn); !ok {
				misses = append(misses, pending{stack: stack, arn: arn})
			}
		}
		// Warm cache: nothing to assume, and crucially no trust
		// convergence — an SSO/assumed-role operator must never have
		// their ephemeral session ARN written as a seeder trust principal.
		if len(misses) == 0 {
			return nil
		}
		// Validate the TOTP before any IAM mutation so a bad code fails
		// before convergence, not inside a validity window.
		if !tokenRE.MatchString(token) {
			return fmt.Errorf("an MFA code is required but the supplied token is not a 6-digit code")
		}
		// Converge only the roles we are about to assume, then run the
		// assumes back-to-back so the single TOTP is consumed inside one
		// validity window instead of being spread across IAM latencies.
		for _, item := range misses {
			if err := a.converge(ctx, item.stack, account); err != nil {
				return err
			}
		}
		for _, item := range misses {
			if err := a.assumeFor(ctx, "aws", item.arn, item.stack, serial, token); err != nil {
				return err
			}
		}
	default:
		return fmt.Errorf("unknown plane %q (carrier supports aws, floci, dev)", plane)
	}
	return nil
}

// PrepareSessionOnly ensures a cached session for read-only status
// checks without mutating the plane: it never converges or creates a
// seeder role, so a dropped role stays dropped. Roles that exist but
// have no cached session are assumed; missing roles are skipped.
func (a *Assumer) PrepareSessionOnly(ctx context.Context, stacks []manifest.Stack, plane, account, serial, token string) error {
	switch plane {
	case "aws", "floci":
	case "dev":
		return nil
	default:
		return fmt.Errorf("unknown plane %q (carrier supports aws, floci, dev)", plane)
	}
	a.account = account
	type pending struct {
		stack manifest.Stack
		arn   string
	}
	var misses []pending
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
		if _, ok := a.Cache.Load(arn); !ok {
			misses = append(misses, pending{stack: stack, arn: arn})
		}
	}
	if len(misses) == 0 {
		return nil
	}
	var existing []pending
	for _, item := range misses {
		exists, err := a.roleExists(ctx, plane, item.stack.SeederRole)
		if err != nil {
			return err
		}
		if exists {
			existing = append(existing, item)
		}
	}
	if len(existing) == 0 {
		return nil
	}
	if plane == "aws" && !tokenRE.MatchString(token) {
		return fmt.Errorf("an MFA code is required but the supplied token is not a 6-digit code")
	}
	for _, item := range existing {
		assumeSerial, assumeToken := serial, token
		if plane == "floci" {
			assumeSerial, assumeToken = "", ""
		}
		if err := a.assumeFor(ctx, plane, item.arn, item.stack, assumeSerial, assumeToken); err != nil {
			return err
		}
	}
	return nil
}

func (a *Assumer) roleExists(ctx context.Context, plane, roleName string) (bool, error) {
	client := a.iamFor(plane)
	if client == nil {
		return false, nil
	}
	_, err := client.GetRole(ctx, &iam.GetRoleInput{RoleName: aws.String(roleName)})
	if err == nil {
		return true, nil
	}
	if isNoSuchEntity(err) {
		return false, nil
	}
	return false, fmt.Errorf("get role %s: %w", roleName, err)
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
	type pending struct {
		stack manifest.Stack
		arn   string
	}
	var misses []pending
	for _, stack := range stacks {
		if stack.SeederRole == "" {
			continue
		}
		arn := roleARN(account, stack.SeederRole)
		if seen[arn] {
			continue
		}
		seen[arn] = true
		if err := a.convergeWith(ctx, "floci", a.iamFor("floci"), principal, stack, account); err != nil {
			return err
		}
		if _, ok := a.Cache.Load(arn); !ok {
			misses = append(misses, pending{stack: stack, arn: arn})
		}
	}
	for _, item := range misses {
		if err := a.assumeFor(ctx, "floci", item.arn, item.stack, "", ""); err != nil {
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
	// Remember current sessions so a failed refresh restores them
	// instead of destroying a still-valid session.
	var previous []Session
	seenPrev := map[string]bool{}
	for _, stack := range stacks {
		if stack.SeederRole == "" {
			continue
		}
		arn := roleARN(account, stack.SeederRole)
		if seenPrev[arn] {
			continue
		}
		seenPrev[arn] = true
		if session, ok := a.Cache.Load(arn); ok {
			previous = append(previous, session)
		}
	}
	notes, err := a.Clear(ctx, stacks, plane, account)
	if err != nil {
		return nil, err
	}
	if plane != "aws" && plane != "floci" {
		return notes, nil
	}
	if err := a.Prepare(ctx, stacks, plane, account, serial, token); err != nil {
		for _, session := range previous {
			_ = a.Cache.Save(session)
		}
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

func (a *Assumer) SeederStatus(plane, account string, stack manifest.Stack) (string, bool) {
	if stack.SeederRole == "" {
		return "", false
	}
	if plane != "aws" && plane != "floci" {
		return stack.SeederRole, false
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
	exists, err := a.roleExists(ctx, plane, stack.SeederRole)
	if err != nil {
		return nil, fmt.Errorf("check seeder role %s: %w", stack.SeederRole, err)
	}
	if !exists {
		if err := a.Cache.Clear(roleARN(account, stack.SeederRole)); err != nil {
			return nil, err
		}
		return []string{fmt.Sprintf("seeder role %s already gone", stack.SeederRole)}, nil
	}
	dropErr := (Converger{IAM: client}).Drop(ctx, stack.SeederRole)
	// Clear the cached session even when the drop partially fails: the
	// session points at a role whose state is now uncertain.
	clearErr := a.Cache.Clear(roleARN(account, stack.SeederRole))
	if dropErr != nil {
		return nil, dropErr
	}
	if clearErr != nil {
		return nil, clearErr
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
		if plane == "floci" {
			// The emulator accepts the static credentials; a dropped
			// seeder role must not block status reads against it.
			return FlociCredentials(plane), nil
		}
		return nil, fmt.Errorf("no valid session for %s — run again to re-authenticate", arn)
	}
	return map[string]string{
		"AWS_ACCESS_KEY_ID":     session.AccessKeyID,
		"AWS_SECRET_ACCESS_KEY": session.SecretAccessKey,
		"AWS_SESSION_TOKEN":     session.SessionToken,
	}, nil
}

func (a *Assumer) converge(ctx context.Context, stack manifest.Stack, account string) error {
	return a.convergeWith(ctx, "aws", a.iamFor("aws"), a.principal, stack, account)
}

func (a *Assumer) convergeWith(ctx context.Context, plane string, client IAMAPI, principal string, stack manifest.Stack, account string) error {
	if a.Manifest == nil {
		return fmt.Errorf("carrier manifest is not configured; cannot converge seeder role %s on plane %s", stack.SeederRole, plane)
	}
	if client == nil {
		return fmt.Errorf("IAM client is not configured for plane %s; cannot converge seeder role %s", plane, stack.SeederRole)
	}
	if principal == "" {
		return fmt.Errorf("carrier identity is unknown on plane %s; call Check before Prepare", plane)
	}
	if plane == "aws" {
		if principalAccount := arnAccountID(principal); principalAccount != "" && principalAccount != account {
			return fmt.Errorf("carrier principal %s belongs to account %s, not target account %s; refusing to converge seeder trust across accounts", principal, principalAccount, account)
		}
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
	var output *sts.AssumeRoleOutput
	var err error
	// Retry only transient failures (throttling, trust propagation lag,
	// 5xx): a just-created/updated role's trust can lag briefly, and the
	// same MFA code can be reused inside this backoff window. Permanent
	// errors (bad MFA, access denied) fail immediately so they surface
	// while the operator can still correct them.
	for attempt := 0; attempt < 3; attempt++ {
		output, err = client.AssumeRole(ctx, input)
		if err == nil {
			break
		}
		if attempt == 2 || !isRetryableSTSError(err) {
			return fmt.Errorf("assume %s: %w", arn, err)
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("assume %s: %w", arn, ctx.Err())
		case <-time.After(time.Duration(attempt+1) * time.Second):
		}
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
	} else if plane == "aws" {
		return fmt.Errorf("assume %s: response has no expiration", arn)
	}
	session := Session{
		RoleARN:         arn,
		AccessKeyID:     *creds.AccessKeyId,
		SecretAccessKey: *creds.SecretAccessKey,
		SessionToken:    *creds.SessionToken,
		ExpiresAt:       expiresAt,
	}
	if plane == "aws" {
		session.Principal = a.principal
	}
	return a.Cache.Save(session)
}

var retryableSTS Codes = []string{
	"Throttling", "ThrottlingException", "TooManyRequestsException",
	"ServiceUnavailable", "ServiceUnavailableException", "InternalError",
	"InternalFailure", "RequestTimeout", "RequestTimeoutException",
	"PriorRequestNotComplete", "RequestLimitExceeded",
}

type Codes []string

func isRetryableSTSError(err error) bool {
	var apiErr smithy.APIError
	if errors.As(err, &apiErr) {
		for _, code := range retryableSTS {
			if apiErr.ErrorCode() == code {
				return true
			}
		}
		return false
	}
	// Non-API errors (transport) are transient by default.
	return true
}

func mfaSerialFor(identity Identity) (string, error) {
	match := userARNRE.FindStringSubmatch(identity.ARN)
	if match == nil {
		return "", fmt.Errorf(
			"cannot derive an MFA device from %q; run orbit under personal IAM user credentials",
			identity.ARN,
		)
	}
	return fmt.Sprintf("arn:%s:iam::%s:mfa/%s", match[1], identity.AccountID, match[2]), nil
}

func roleARN(account, name string) string {
	return fmt.Sprintf("arn:aws:iam::%s:role/%s", account, name)
}
