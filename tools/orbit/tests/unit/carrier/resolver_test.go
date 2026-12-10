package carrier_test

import (
	"context"
	"errors"
	"testing"

	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/carrier"
)

func TestResolverReturnsConstantForNonAWS(t *testing.T) {
	resolver := &carrier.Resolver{}
	for _, plane := range []string{"floci", "dev"} {
		account, err := resolver.Resolve(context.Background(), plane)
		if err != nil {
			t.Fatal(err)
		}
		if account != "000000000000" {
			t.Errorf("%s account = %q, want 000000000000", plane, account)
		}
	}
	if _, err := resolver.Resolve(context.Background(), "local"); err == nil {
		t.Error("unknown plane should error, not resolve to the fake account")
	}
}

func TestResolverResolvesAWSIdentity(t *testing.T) {
	resolver := &carrier.Resolver{STS: &fakeSTS{account: "123456789012", arn: "arn:aws:iam::123456789012:user/alice"}}
	account, err := resolver.Resolve(context.Background(), "aws")
	if err != nil {
		t.Fatal(err)
	}
	if account != "123456789012" {
		t.Errorf("account = %q", account)
	}
}

func TestResolverPropagatesError(t *testing.T) {
	want := errors.New("access denied")
	resolver := &carrier.Resolver{STS: &fakeSTS{err: want}}
	if _, err := resolver.Resolve(context.Background(), "aws"); !errors.Is(err, want) {
		t.Fatalf("err = %v, want %v", err, want)
	}
}
