package carrier

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"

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
}

type Converger struct {
	IAM IAMAPI
}

func (c Converger) Converge(ctx context.Context, roleName, principal string, policy any) error {
	if roleName == "" {
		return nil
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
	if err != nil || output == nil || output.Role == nil {
		return c.create(ctx, roleName, desiredTrust, desiredPolicy)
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
	if role.MaxSessionDuration == nil || *role.MaxSessionDuration < sessionCap {
		if _, err := c.IAM.UpdateRole(ctx, &iam.UpdateRoleInput{
			RoleName:           aws.String(roleName),
			MaxSessionDuration: aws.Int32(sessionCap),
		}); err != nil {
			return fmt.Errorf("raise %s session cap: %w", roleName, err)
		}
	}

	attached, err := c.IAM.GetRolePolicy(ctx, &iam.GetRolePolicyInput{
		RoleName:   aws.String(roleName),
		PolicyName: aws.String(seederPolicyName),
	})
	currentPolicy, ok := decodedPolicy(attached, err)
	if !ok || currentPolicy != desiredPolicy {
		return c.putPolicy(ctx, roleName, desiredPolicy)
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
	if _, err := c.IAM.DeleteRole(ctx, &iam.DeleteRoleInput{
		RoleName: aws.String(roleName),
	}); err != nil && !isNoSuchEntity(err) {
		return fmt.Errorf("delete %s role: %w", roleName, err)
	}
	return nil
}

func isNoSuchEntity(err error) bool {
	var apiErr smithy.APIError
	return errors.As(err, &apiErr) && apiErr.ErrorCode() == "NoSuchEntity"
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
	data, err := json.Marshal(value)
	if err != nil {
		return "", fmt.Errorf("encode IAM policy: %w", err)
	}
	return string(data), nil
}
