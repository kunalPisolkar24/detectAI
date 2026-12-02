package carrier_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/service/sts"
	"github.com/aws/aws-sdk-go-v2/service/sts/types"

	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/carrier"
	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/manifest"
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

type assumeCall struct {
	arn      string
	serial   string
	token    string
	roleName string
}

type fakeAssume struct {
	calls   []assumeCall
	creds   *types.Credentials
	err     error
	failFor string
}

func (f *fakeAssume) AssumeRole(_ context.Context, params *sts.AssumeRoleInput, _ ...func(*sts.Options)) (*sts.AssumeRoleOutput, error) {
	call := assumeCall{}
	if params.RoleArn != nil {
		call.arn = *params.RoleArn
	}
	if params.SerialNumber != nil {
		call.serial = *params.SerialNumber
	}
	if params.TokenCode != nil {
		call.token = *params.TokenCode
	}
	if params.RoleSessionName != nil {
		call.roleName = *params.RoleSessionName
	}
	f.calls = append(f.calls, call)
	if f.err != nil || (f.failFor != "" && call.arn == f.failFor) {
		if f.err == nil {
			return nil, errAssumeFailed
		}
		return nil, f.err
	}
	creds := f.creds
	if creds == nil {
		expiry := time.Now().UTC().Add(12 * time.Hour)
		creds = &types.Credentials{
			AccessKeyId:     strptr("AKIAFAKE"),
			SecretAccessKey: strptr("secret"),
			SessionToken:    strptr("token"),
			Expiration:      &expiry,
		}
	}
	return &sts.AssumeRoleOutput{Credentials: creds}, nil
}

func strptr(s string) *string { return &s }

var errAssumeFailed = errors.New("assume failed")

func stacksWithRoles(names ...string) []manifest.Stack {
	out := make([]manifest.Stack, 0, len(names))
	for _, name := range names {
		out = append(out, manifest.Stack{Name: name, Slug: name, SeederRole: "detectai-" + name + "-seeder"})
	}
	return out
}

func loadPolicyCatalog(t *testing.T, content string) *manifest.Manifest {
	t.Helper()
	path := filepath.Join(t.TempDir(), "orbit.yaml")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	m, err := manifest.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func validSession(arn string) carrier.Session {
	return carrier.Session{
		RoleARN:         arn,
		AccessKeyID:     "AKIAFAKE",
		SecretAccessKey: "secret",
		SessionToken:    "token",
		ExpiresAt:       time.Now().UTC().Add(12 * time.Hour),
	}
}
