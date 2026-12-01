package carrier_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/carrier"
)

func TestResolveIdentity(t *testing.T) {
	client := &fakeSTS{account: "123456789012", arn: "arn:aws:iam::123456789012:user/alice"}
	identity, err := carrier.ResolveIdentity(context.Background(), client)
	if err != nil {
		t.Fatal(err)
	}
	if identity.AccountID != "123456789012" || identity.ARN != "arn:aws:iam::123456789012:user/alice" {
		t.Errorf("identity = %+v", identity)
	}
	if client.calls != 1 {
		t.Errorf("STS calls = %d, want 1", client.calls)
	}
}

func TestResolveIdentityRejectsNilClient(t *testing.T) {
	_, err := carrier.ResolveIdentity(context.Background(), nil)
	if err == nil || !strings.Contains(err.Error(), "no STS client") {
		t.Fatalf("err = %v", err)
	}
}

func TestResolveIdentityPropagatesSTSError(t *testing.T) {
	want := errors.New("access denied")
	_, err := carrier.ResolveIdentity(context.Background(), &fakeSTS{err: want})
	if !errors.Is(err, want) {
		t.Fatalf("err = %v, want %v", err, want)
	}
	if !strings.Contains(err.Error(), "resolve AWS identity") {
		t.Errorf("err = %q, want context", err)
	}
}

func TestResolveIdentityRejectsIncompleteResponse(t *testing.T) {
	for _, tc := range []struct {
		name    string
		account string
		arn     string
	}{
		{"missing account", "", "arn:aws:iam::123456789012:user/alice"},
		{"missing arn", "123456789012", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := carrier.ResolveIdentity(context.Background(), &fakeSTS{account: tc.account, arn: tc.arn})
			if err == nil || !strings.Contains(err.Error(), "lacks an account or ARN") {
				t.Fatalf("err = %v", err)
			}
		})
	}
}

func TestResolveIdentityRejectsRoot(t *testing.T) {
	_, err := carrier.ResolveIdentity(context.Background(), &fakeSTS{
		account: "123456789012",
		arn:     "arn:aws:iam::123456789012:root",
	})
	if err == nil || !strings.Contains(err.Error(), "account root") {
		t.Fatalf("err = %v", err)
	}
}

func TestResolveIdentityRejectsSeederSession(t *testing.T) {
	_, err := carrier.ResolveIdentity(context.Background(), &fakeSTS{
		account: "123456789012",
		arn:     "arn:aws:sts::123456789012:assumed-role/detectai-chats-seeder/session",
	})
	if err == nil || !strings.Contains(err.Error(), "already a seeder session") {
		t.Fatalf("err = %v", err)
	}
}

func TestResolveIdentityAllowsRegularRoleSession(t *testing.T) {
	_, err := carrier.ResolveIdentity(context.Background(), &fakeSTS{
		account: "123456789012",
		arn:     "arn:aws:sts::123456789012:assumed-role/developer/session",
	})
	if err != nil {
		t.Fatalf("regular role session should be allowed: %v", err)
	}
}
