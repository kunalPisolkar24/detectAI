package carrier_test

import (
	"context"
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/iam"
	iamtypes "github.com/aws/aws-sdk-go-v2/service/iam/types"
	"github.com/aws/smithy-go"

	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/carrier"
)

func TestConvergeGetRoleAccessDeniedDoesNotCreate(t *testing.T) {
	fake := &fakeIAM{roleErr: &smithy.GenericAPIError{Code: "AccessDenied", Message: "denied"}}
	converger := carrier.Converger{IAM: fake}
	err := converger.Converge(context.Background(), "detectai-svc-seeder", callerARN, map[string]any{"Version": "2012-10-17"})
	if err == nil || !strings.Contains(err.Error(), "get role") {
		t.Fatalf("err = %v, want get role failure", err)
	}
	for _, call := range fake.calls {
		if call == "create-role" || call == "put-policy" {
			t.Errorf("calls = %v, must not create on AccessDenied", fake.calls)
		}
	}
}

func TestConvergeGetRolePolicyAccessDeniedPropagates(t *testing.T) {
	seed := &fakeIAM{}
	if err := (carrier.Converger{IAM: seed}).Converge(context.Background(), "detectai-svc-seeder", callerARN, testPolicy()); err != nil {
		t.Fatal(err)
	}
	cap := int32(43200)
	fake := &fakeIAM{
		role: &iam.GetRoleOutput{Role: &iamtypes.Role{
			RoleName:                 aws.String("detectai-svc-seeder"),
			AssumeRolePolicyDocument: aws.String(seed.createdTrust),
			MaxSessionDuration:       &cap,
		}},
		attached:    seed.putPolicy,
		attachedErr: &smithy.GenericAPIError{Code: "AccessDenied", Message: "denied"},
	}
	err := (carrier.Converger{IAM: fake}).Converge(context.Background(), "detectai-svc-seeder", callerARN, testPolicy())
	if err == nil || !strings.Contains(err.Error(), "get detectai-svc-seeder policy") {
		t.Fatalf("err = %v, want get-policy failure", err)
	}
}
