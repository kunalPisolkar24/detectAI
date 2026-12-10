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

func TestEnvCredentials(t *testing.T) {
	env := map[string]string{
		"AWS_ACCESS_KEY_ID":     "AKIAEXAMPLE",
		"AWS_SECRET_ACCESS_KEY": "secret",
		"AWS_SESSION_TOKEN":     "token",
	}

	floci, err := carrier.EnvCredentials("floci", env).Retrieve(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if floci.AccessKeyID != "test" || floci.SecretAccessKey != "test" || floci.SessionToken != "" {
		t.Errorf("floci credentials = %+v, want the emulator fakes to win over env", floci)
	}

	awsCreds, err := carrier.EnvCredentials("aws", env).Retrieve(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if awsCreds.AccessKeyID != "AKIAEXAMPLE" || awsCreds.SecretAccessKey != "secret" || awsCreds.SessionToken != "token" {
		t.Errorf("aws credentials = %+v, want the env triplet", awsCreds)
	}
}

func TestBasicCredentialsOtherPlanesInheritAmbient(t *testing.T) {
	for _, plane := range []string{"aws", "dev"} {
		got, err := carrier.Basic{}.For(context.Background(), plane, manifest.Stack{})
		if err != nil {
			t.Fatal(err)
		}
		if got != nil {
			t.Errorf("%s credentials = %v, want nil for ambient inheritance", plane, got)
		}
	}
	if _, err := (carrier.Basic{}).For(context.Background(), "local", manifest.Stack{}); err == nil {
		t.Error("unknown plane local should error, not inherit ambient credentials")
	}
}
