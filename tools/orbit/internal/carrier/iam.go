package carrier

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/iam"
	"github.com/aws/smithy-go"
)

const (
	seederPolicyName = "seeder-policy"
	sessionCap       = 12 * 60 * 60
)

type IAMAPI interface {
	GetRole(ctx context.Context, params *iam.GetRoleInput, optFns ...func(*iam.Options)) (*iam.GetRoleOutput, error)
	CreateRole(ctx context.Context, params *iam.CreateRoleInput, optFns ...func(*iam.Options)) (*iam.CreateRoleOutput, error)
	UpdateAssumeRolePolicy(ctx context.Context, params *iam.UpdateAssumeRolePolicyInput, optFns ...func(*iam.Options)) (*iam.UpdateAssumeRolePolicyOutput, error)
	UpdateRole(ctx context.Context, params *iam.UpdateRoleInput, optFns ...func(*iam.Options)) (*iam.UpdateRoleOutput, error)
	GetRolePolicy(ctx context.Context, params *iam.GetRolePolicyInput, optFns ...func(*iam.Options)) (*iam.GetRolePolicyOutput, error)
	PutRolePolicy(ctx context.Context, params *iam.PutRolePolicyInput, optFns ...func(*iam.Options)) (*iam.PutRolePolicyOutput, error)
	DeleteRolePolicy(ctx context.Context, params *iam.DeleteRolePolicyInput, optFns ...func(*iam.Options)) (*iam.DeleteRolePolicyOutput, error)
	DeleteRole(ctx context.Context, params *iam.DeleteRoleInput, optFns ...func(*iam.Options)) (*iam.DeleteRoleOutput, error)
	ListRolePolicies(ctx context.Context, params *iam.ListRolePoliciesInput, optFns ...func(*iam.Options)) (*iam.ListRolePoliciesOutput, error)
	ListAttachedRolePolicies(ctx context.Context, params *iam.ListAttachedRolePoliciesInput, optFns ...func(*iam.Options)) (*iam.ListAttachedRolePoliciesOutput, error)
	DetachRolePolicy(ctx context.Context, params *iam.DetachRolePolicyInput, optFns ...func(*iam.Options)) (*iam.DetachRolePolicyOutput, error)
}

type Converger struct {
	IAM IAMAPI
}

func (c Converger) Converge(ctx context.Context, roleName, principal string, policy any) error {
	if roleName == "" {
		return fmt.Errorf("cannot converge a seeder role with an empty name")
	}
	if strings.Contains(principal, ":assumed-role/") {
		return fmt.Errorf("refusing to anchor seeder trust to an assumed-role session ARN (%s); converge as the durable IAM user principal instead", principal)
	}
	trust := map[string]any{
		"Version": "2012-10-17",
		"Statement": []any{map[string]any{
			"Effect":    "Allow",
			"Principal": map[string]any{"AWS": principal},
			"Action":    "sts:AssumeRole",
			"Condition": map[string]any{
				"Bool": map[string]any{"aws:MultiFactorAuthPresent": "true"},
			},
		}},
	}
	desiredTrust, err := canonical(trust)
	if err != nil {
		return err
	}
	desiredPolicy, err := canonical(policy)
	if err != nil {
		return err
	}

	output, err := c.IAM.GetRole(ctx, &iam.GetRoleInput{RoleName: aws.String(roleName)})
	if err != nil && !isNoSuchEntity(err) {
		return fmt.Errorf("get role %s: %w", roleName, err)
	}
	if err != nil {
		if err := c.create(ctx, roleName, desiredTrust, desiredPolicy); err != nil {
			if !isEntityAlreadyExists(err) {
				return err
			}
			// Lost a create race with another process: re-read and
			// fall through to the update path below.
			output, err = c.IAM.GetRole(ctx, &iam.GetRoleInput{RoleName: aws.String(roleName)})
			if err != nil {
				return fmt.Errorf("get role %s after create race: %w", roleName, err)
			}
			if output == nil || output.Role == nil {
				return fmt.Errorf("get role %s after create race: empty response", roleName)
			}
		} else {
			return nil
		}
	}
	if output == nil || output.Role == nil {
		return fmt.Errorf("get role %s: empty response", roleName)
	}
	role := output.Role

	currentTrust, ok := decodeDocument(role.AssumeRolePolicyDocument)
	if !ok || currentTrust != desiredTrust {
		if _, err := c.IAM.UpdateAssumeRolePolicy(ctx, &iam.UpdateAssumeRolePolicyInput{
			RoleName:       aws.String(roleName),
			PolicyDocument: aws.String(desiredTrust),
		}); err != nil {
			return fmt.Errorf("re-anchor %s trust: %w", roleName, err)
		}
	}
	if role.MaxSessionDuration == nil || *role.MaxSessionDuration != sessionCap {
		if _, err := c.IAM.UpdateRole(ctx, &iam.UpdateRoleInput{
			RoleName:           aws.String(roleName),
			MaxSessionDuration: aws.Int32(sessionCap),
		}); err != nil {
			return fmt.Errorf("set %s session cap: %w", roleName, err)
		}
	}

	attached, err := c.IAM.GetRolePolicy(ctx, &iam.GetRolePolicyInput{
		RoleName:   aws.String(roleName),
		PolicyName: aws.String(seederPolicyName),
	})
	if err != nil && !isNoSuchEntity(err) {
		return fmt.Errorf("get %s policy: %w", roleName, err)
	}
	currentPolicy, ok := decodedPolicy(attached, err)
	if !ok || currentPolicy != desiredPolicy {
		if err := c.putPolicy(ctx, roleName, desiredPolicy); err != nil {
			return err
		}
	}
	return c.removeExtraPolicies(ctx, roleName)
}

// removeExtraPolicies deletes/detaches every policy on the role other
// than orbit's seeder-policy: convergence must not leave broader drift
// attached to a least-privilege role.
func (c Converger) removeExtraPolicies(ctx context.Context, roleName string) error {
	inline, err := c.IAM.ListRolePolicies(ctx, &iam.ListRolePoliciesInput{RoleName: aws.String(roleName)})
	if err != nil {
		return fmt.Errorf("list inline policies on %s: %w", roleName, err)
	}
	if inline != nil {
		for _, name := range inline.PolicyNames {
			if name == seederPolicyName {
				continue
			}
			if _, err := c.IAM.DeleteRolePolicy(ctx, &iam.DeleteRolePolicyInput{
				RoleName:   aws.String(roleName),
				PolicyName: aws.String(name),
			}); err != nil {
				return fmt.Errorf("delete extra inline policy %s on %s: %w", name, roleName, err)
			}
		}
	}
	attachedPolicies, err := c.IAM.ListAttachedRolePolicies(ctx, &iam.ListAttachedRolePoliciesInput{RoleName: aws.String(roleName)})
	if err != nil {
		return fmt.Errorf("list attached policies on %s: %w", roleName, err)
	}
	if attachedPolicies != nil {
		for _, policy := range attachedPolicies.AttachedPolicies {
			if _, err := c.IAM.DetachRolePolicy(ctx, &iam.DetachRolePolicyInput{
				RoleName:  aws.String(roleName),
				PolicyArn: policy.PolicyArn,
			}); err != nil {
				return fmt.Errorf("detach extra policy %s from %s: %w", aws.ToString(policy.PolicyArn), roleName, err)
			}
		}
	}
	return nil
}

func (c Converger) create(ctx context.Context, roleName, trust, policy string) error {
	if _, err := c.IAM.CreateRole(ctx, &iam.CreateRoleInput{
		RoleName:                 aws.String(roleName),
		AssumeRolePolicyDocument: aws.String(trust),
		MaxSessionDuration:       aws.Int32(sessionCap),
	}); err != nil {
		return fmt.Errorf("create %s: %w", roleName, err)
	}
	return c.putPolicy(ctx, roleName, policy)
}

func (c Converger) putPolicy(ctx context.Context, roleName, policy string) error {
	if _, err := c.IAM.PutRolePolicy(ctx, &iam.PutRolePolicyInput{
		RoleName:       aws.String(roleName),
		PolicyName:     aws.String(seederPolicyName),
		PolicyDocument: aws.String(policy),
	}); err != nil {
		return fmt.Errorf("attach %s policy: %w", roleName, err)
	}
	return nil
}

func (c Converger) Drop(ctx context.Context, roleName string) error {
	if roleName == "" {
		return nil
	}
	if _, err := c.IAM.DeleteRolePolicy(ctx, &iam.DeleteRolePolicyInput{
		RoleName:   aws.String(roleName),
		PolicyName: aws.String(seederPolicyName),
	}); err != nil && !isNoSuchEntity(err) {
		return fmt.Errorf("delete %s policy: %w", roleName, err)
	}
	if err := c.removeExtraPolicies(ctx, roleName); err != nil {
		return err
	}
	if _, err := c.IAM.DeleteRole(ctx, &iam.DeleteRoleInput{
		RoleName: aws.String(roleName),
	}); err != nil && !isNoSuchEntity(err) {
		if isAPIErrorCode(err, "DeleteConflict") {
			return fmt.Errorf("delete %s role: role still has attached policies or instance profiles (DeleteConflict); detach them and retry: %w", roleName, err)
		}
		return fmt.Errorf("delete %s role: %w", roleName, err)
	}
	return nil
}

func isNoSuchEntity(err error) bool {
	return isAPIErrorCode(err, "NoSuchEntity")
}

func isEntityAlreadyExists(err error) bool {
	return isAPIErrorCode(err, "EntityAlreadyExists")
}

func isAPIErrorCode(err error, code string) bool {
	var apiErr smithy.APIError
	return errors.As(err, &apiErr) && apiErr.ErrorCode() == code
}

func decodedPolicy(output *iam.GetRolePolicyOutput, err error) (string, bool) {
	if err != nil || output == nil {
		return "", false
	}
	return decodeDocument(output.PolicyDocument)
}

func decodeDocument(raw *string) (string, bool) {
	if raw == nil {
		return "", false
	}
	decoded, err := url.QueryUnescape(*raw)
	if err != nil {
		decoded = *raw
	}
	var value any
	if err := json.Unmarshal([]byte(decoded), &value); err != nil {
		return "", false
	}
	canonicalForm, err := canonical(value)
	if err != nil {
		return "", false
	}
	return canonicalForm, true
}

func canonical(value any) (string, error) {
	// Round-trip through JSON first so desired documents built from
	// typed slices ([]string, []map[string]any) normalize identically to
	// live documents decoded as []any/map[string]any.
	raw, err := json.Marshal(value)
	if err != nil {
		return "", fmt.Errorf("encode IAM policy: %w", err)
	}
	var decoded any
	if err := json.Unmarshal(raw, &decoded); err != nil {
		return "", fmt.Errorf("decode IAM policy: %w", err)
	}
	data, err := json.Marshal(normalizePolicyValue(decoded))
	if err != nil {
		return "", fmt.Errorf("encode IAM policy: %w", err)
	}
	return string(data), nil
}

// normalizePolicyValue makes desired-vs-live IAM document comparison
// insensitive to AWS's normalizations: scalar Action/Resource values
// become lists, empty Sid is dropped, list order and statement order are
// sorted.
func normalizePolicyValue(value any) any {
	switch v := value.(type) {
	case map[string]any:
		out := make(map[string]any, len(v))
		for key, item := range v {
			if key == "Sid" {
				if text, ok := item.(string); ok && text == "" {
					continue
				}
			}
			normalized := normalizePolicyValue(item)
			if key == "Action" || key == "Resource" || key == "AWS" {
				if text, ok := normalized.(string); ok {
					normalized = []any{text}
				}
			}
			out[key] = normalized
		}
		return out
	case []any:
		out := make([]any, len(v))
		for i, item := range v {
			out[i] = normalizePolicyValue(item)
		}
		if isStringList(out) {
			sortStrings(out)
		}
		if isStatementList(out) {
			sortStatements(out)
		}
		return out
	default:
		return value
	}
}

func isStringList(items []any) bool {
	for _, item := range items {
		if _, ok := item.(string); !ok {
			return false
		}
	}
	return len(items) > 0
}

func isStatementList(items []any) bool {
	for _, item := range items {
		stmt, ok := item.(map[string]any)
		if !ok {
			return false
		}
		if _, ok := stmt["Sid"].(string); !ok {
			return false
		}
	}
	return len(items) > 0
}

func sortStatements(items []any) {
	sid := func(item any) string {
		if stmt, ok := item.(map[string]any); ok {
			if text, ok := stmt["Sid"].(string); ok {
				return text
			}
		}
		return ""
	}
	for i := 1; i < len(items); i++ {
		for j := i; j > 0 && sid(items[j-1]) > sid(items[j]); j-- {
			items[j-1], items[j] = items[j], items[j-1]
		}
	}
}

func sortStrings(items []any) {
	for i := 1; i < len(items); i++ {
		for j := i; j > 0; j-- {
			a, b := items[j-1].(string), items[j].(string)
			if a <= b {
				break
			}
			items[j-1], items[j] = b, a
		}
	}
}
