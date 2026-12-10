package carrier_test

import (
	"context"
	"errors"
	"net/url"
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/iam"
	iamtypes "github.com/aws/aws-sdk-go-v2/service/iam/types"
	"github.com/aws/smithy-go"

	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/carrier"
)

const callerARN = "arn:aws:iam::123456789012:user/alice"

type fakeIAM struct {
	role        *iam.GetRoleOutput
	roleErr     error
	attached    string
	attachedErr error

	createErr error
	trustErr  error
	capErr    error
	putErr    error

	deletePolicyErr error
	deleteRoleErr   error
	droppedPolicy   string
	droppedRole     string

	calls        []string
	createdTrust string
	putPolicy    string

	inlinePolicies   []string
	attachedManaged  []string
	deletedInline    []string
	detachedPolicies []string
}

func (f *fakeIAM) ListRolePolicies(_ context.Context, _ *iam.ListRolePoliciesInput, _ ...func(*iam.Options)) (*iam.ListRolePoliciesOutput, error) {
	return &iam.ListRolePoliciesOutput{PolicyNames: f.inlinePolicies}, nil
}

func (f *fakeIAM) ListAttachedRolePolicies(_ context.Context, _ *iam.ListAttachedRolePoliciesInput, _ ...func(*iam.Options)) (*iam.ListAttachedRolePoliciesOutput, error) {
	out := &iam.ListAttachedRolePoliciesOutput{}
	for _, arn := range f.attachedManaged {
		policyARN := arn
		out.AttachedPolicies = append(out.AttachedPolicies, iamtypes.AttachedPolicy{PolicyArn: &policyARN})
	}
	return out, nil
}

func (f *fakeIAM) DetachRolePolicy(_ context.Context, params *iam.DetachRolePolicyInput, _ ...func(*iam.Options)) (*iam.DetachRolePolicyOutput, error) {
	if params.PolicyArn != nil {
		f.detachedPolicies = append(f.detachedPolicies, *params.PolicyArn)
	}
	return &iam.DetachRolePolicyOutput{}, nil
}

func (f *fakeIAM) GetRole(_ context.Context, _ *iam.GetRoleInput, _ ...func(*iam.Options)) (*iam.GetRoleOutput, error) {
	f.calls = append(f.calls, "get-role")
	if f.roleErr != nil {
		return nil, f.roleErr
	}
	if f.role == nil {
		return nil, &smithy.GenericAPIError{Code: "NoSuchEntity", Message: "not found"}
	}
	return f.role, nil
}

func (f *fakeIAM) CreateRole(_ context.Context, params *iam.CreateRoleInput, _ ...func(*iam.Options)) (*iam.CreateRoleOutput, error) {
	f.calls = append(f.calls, "create-role")
	if params.AssumeRolePolicyDocument != nil {
		f.createdTrust = *params.AssumeRolePolicyDocument
	}
	if f.createErr != nil {
		return nil, f.createErr
	}
	return &iam.CreateRoleOutput{}, nil
}

func (f *fakeIAM) UpdateAssumeRolePolicy(_ context.Context, params *iam.UpdateAssumeRolePolicyInput, _ ...func(*iam.Options)) (*iam.UpdateAssumeRolePolicyOutput, error) {
	f.calls = append(f.calls, "update-trust")
	if params.PolicyDocument != nil {
		f.createdTrust = *params.PolicyDocument
	}
	return &iam.UpdateAssumeRolePolicyOutput{}, f.trustErr
}

func (f *fakeIAM) UpdateRole(_ context.Context, _ *iam.UpdateRoleInput, _ ...func(*iam.Options)) (*iam.UpdateRoleOutput, error) {
	f.calls = append(f.calls, "update-cap")
	return &iam.UpdateRoleOutput{}, f.capErr
}

func (f *fakeIAM) GetRolePolicy(_ context.Context, _ *iam.GetRolePolicyInput, _ ...func(*iam.Options)) (*iam.GetRolePolicyOutput, error) {
	f.calls = append(f.calls, "get-policy")
	if f.attachedErr != nil {
		return nil, f.attachedErr
	}
	return &iam.GetRolePolicyOutput{PolicyDocument: aws.String(f.attached)}, nil
}

func (f *fakeIAM) PutRolePolicy(_ context.Context, params *iam.PutRolePolicyInput, _ ...func(*iam.Options)) (*iam.PutRolePolicyOutput, error) {
	f.calls = append(f.calls, "put-policy")
	if params.PolicyDocument != nil {
		f.putPolicy = *params.PolicyDocument
	}
	return &iam.PutRolePolicyOutput{}, f.putErr
}

func (f *fakeIAM) DeleteRolePolicy(_ context.Context, params *iam.DeleteRolePolicyInput, _ ...func(*iam.Options)) (*iam.DeleteRolePolicyOutput, error) {
	f.calls = append(f.calls, "delete-policy")
	if params.PolicyName != nil {
		f.deletedInline = append(f.deletedInline, *params.PolicyName)
	}
	if params.RoleName != nil {
		f.droppedPolicy = *params.RoleName
	}
	return &iam.DeleteRolePolicyOutput{}, f.deletePolicyErr
}

func (f *fakeIAM) DeleteRole(_ context.Context, params *iam.DeleteRoleInput, _ ...func(*iam.Options)) (*iam.DeleteRoleOutput, error) {
	f.calls = append(f.calls, "delete-role")
	if params.RoleName != nil {
		f.droppedRole = *params.RoleName
	}
	return &iam.DeleteRoleOutput{}, f.deleteRoleErr
}

func testPolicy() map[string]any {
	return map[string]any{
		"Version": "2012-10-17",
		"Statement": []any{map[string]any{
			"Sid": "State", "Effect": "Allow", "Action": []string{"s3:PutObject"}, "Resource": []string{"*"},
		}},
	}
}

func assertCalls(t *testing.T, got, want []string) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("calls = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("call[%d] = %q, want %q (calls = %v)", i, got[i], want[i], got)
		}
	}
}

func TestDropDeletesPolicyThenRole(t *testing.T) {
	iamClient := &fakeIAM{}
	if err := (carrier.Converger{IAM: iamClient}).Drop(context.Background(), "detectai-svc-seeder"); err != nil {
		t.Fatal(err)
	}
	assertCalls(t, iamClient.calls, []string{"delete-policy", "delete-role"})
	if iamClient.droppedPolicy != "detectai-svc-seeder" || iamClient.droppedRole != "detectai-svc-seeder" {
		t.Errorf("dropped policy/role = %q / %q", iamClient.droppedPolicy, iamClient.droppedRole)
	}
}

func TestDropToleratesMissingRole(t *testing.T) {
	missing := &smithy.GenericAPIError{Code: "NoSuchEntity", Message: "not found"}
	iamClient := &fakeIAM{deletePolicyErr: missing, deleteRoleErr: missing}
	if err := (carrier.Converger{IAM: iamClient}).Drop(context.Background(), "detectai-svc-seeder"); err != nil {
		t.Fatalf("dropping a missing role should be tolerated: %v", err)
	}
}

func TestConvergeCreatesMissingRole(t *testing.T) {
	iamClient := &fakeIAM{}
	if err := (carrier.Converger{IAM: iamClient}).Converge(context.Background(), "detectai-svc-seeder", callerARN, testPolicy()); err != nil {
		t.Fatal(err)
	}
	assertCalls(t, iamClient.calls, []string{"get-role", "create-role", "put-policy"})
	if !strings.Contains(iamClient.createdTrust, callerARN) || !strings.Contains(iamClient.createdTrust, "MultiFactorAuthPresent") {
		t.Errorf("trust = %q", iamClient.createdTrust)
	}
	if !strings.Contains(iamClient.putPolicy, "s3:PutObject") {
		t.Errorf("policy = %q", iamClient.putPolicy)
	}
}

func TestConvergeRepairsDrift(t *testing.T) {
	stale := url.QueryEscape(`{"Version":"2012-10-17","Statement":[]}`)
	cap := int32(3600)
	iamClient := &fakeIAM{
		role: &iam.GetRoleOutput{Role: &iamtypes.Role{
			RoleName:                 aws.String("detectai-svc-seeder"),
			AssumeRolePolicyDocument: aws.String(stale),
			MaxSessionDuration:       &cap,
		}},
		attached: url.QueryEscape(`{"Version":"2012-10-17","Statement":[]}`),
	}
	if err := (carrier.Converger{IAM: iamClient}).Converge(context.Background(), "detectai-svc-seeder", callerARN, testPolicy()); err != nil {
		t.Fatal(err)
	}
	assertCalls(t, iamClient.calls, []string{"get-role", "update-trust", "update-cap", "get-policy", "put-policy"})
}

func TestConvergeLeavesConvergedRoleAlone(t *testing.T) {
	iamClient := &fakeIAM{}
	converger := carrier.Converger{IAM: iamClient}
	if err := converger.Converge(context.Background(), "detectai-svc-seeder", callerARN, testPolicy()); err != nil {
		t.Fatal(err)
	}
	cap := int32(43200)
	converged := &fakeIAM{
		role: &iam.GetRoleOutput{Role: &iamtypes.Role{
			RoleName:                 aws.String("detectai-svc-seeder"),
			AssumeRolePolicyDocument: aws.String(iamClient.createdTrust),
			MaxSessionDuration:       &cap,
		}},
		attached: iamClient.putPolicy,
	}
	if err := (carrier.Converger{IAM: converged}).Converge(context.Background(), "detectai-svc-seeder", callerARN, testPolicy()); err != nil {
		t.Fatal(err)
	}
	assertCalls(t, converged.calls, []string{"get-role", "get-policy"})
}

func TestConvergeSkipsEmptyRole(t *testing.T) {
	iamClient := &fakeIAM{}
	if err := (carrier.Converger{IAM: iamClient}).Converge(context.Background(), "", callerARN, testPolicy()); err == nil {
		t.Fatal("converging an empty role name must error, not silently succeed")
	}
	if len(iamClient.calls) != 0 {
		t.Errorf("calls = %v, want none", iamClient.calls)
	}
}

func TestConvergePropagatesErrors(t *testing.T) {
	for _, tc := range []struct {
		name   string
		client *fakeIAM
		want   string
	}{
		{"create", &fakeIAM{createErr: errAssumeFailed}, "create"},
		{"trust", &fakeIAM{
			role: &iam.GetRoleOutput{Role: &iamtypes.Role{
				AssumeRolePolicyDocument: aws.String(url.QueryEscape(`{}`)),
				MaxSessionDuration:       aws.Int32(43200),
			}},
			trustErr: errAssumeFailed,
		}, "re-anchor"},
		{"put policy", &fakeIAM{putErr: errAssumeFailed}, "attach"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := (carrier.Converger{IAM: tc.client}).Converge(context.Background(), "detectai-svc-seeder", callerARN, testPolicy())
			if !errors.Is(err, errAssumeFailed) {
				t.Fatalf("err = %v, want %v", err, errAssumeFailed)
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Errorf("err = %q, want it to contain %q", err, tc.want)
			}
		})
	}
}
