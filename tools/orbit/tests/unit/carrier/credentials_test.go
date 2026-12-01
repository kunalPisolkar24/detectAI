package carrier_test

import (
	"context"
	"testing"

	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/carrier"
	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/manifest"
)

func TestBasicCredentialsFloci(t *testing.T) {
	got, err := carrier.Basic{}.For(context.Background(), "floci", manifest.Stack{})
	if err != nil {
		t.Fatal(err)
	}
	if got["AWS_ACCESS_KEY_ID"] != "test" || got["AWS_SECRET_ACCESS_KEY"] != "test" {
		t.Fatalf("floci credentials = %v", got)
	}
}

func TestBasicCredentialsOtherPlanesInheritAmbient(t *testing.T) {
	for _, plane := range []string{"aws", "dev", "local"} {
		got, err := carrier.Basic{}.For(context.Background(), plane, manifest.Stack{})
		if err != nil {
			t.Fatal(err)
		}
		if got != nil {
			t.Errorf("%s credentials = %v, want nil for ambient inheritance", plane, got)
		}
	}
}
