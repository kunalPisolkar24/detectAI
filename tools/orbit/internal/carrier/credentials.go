package carrier

import (
	"context"
	"fmt"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"

	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/manifest"
)

type Credentials interface {
	For(ctx context.Context, plane string, stack manifest.Stack) (map[string]string, error)
}

type Basic struct{}

func (Basic) For(_ context.Context, plane string, _ manifest.Stack) (map[string]string, error) {
	switch plane {
	case "floci", "aws", "dev":
		return FlociCredentials(plane), nil
	default:
		return nil, fmt.Errorf("unknown plane %q", plane)
	}
}

type incompleteCredentialsProvider struct{ message string }

func (p incompleteCredentialsProvider) Retrieve(_ context.Context) (aws.Credentials, error) {
	return aws.Credentials{}, fmt.Errorf("%s", p.message)
}

func EnvCredentials(plane string, env map[string]string) aws.CredentialsProvider {
	overrides := FlociCredentials(plane)
	if overrides == nil {
		overrides = env
	}
	keyID := overrides["AWS_ACCESS_KEY_ID"]
	secret := overrides["AWS_SECRET_ACCESS_KEY"]
	token := overrides["AWS_SESSION_TOKEN"]
	present := keyID != "" || secret != "" || token != ""
	if present && (keyID == "" || secret == "") {
		// A partial credential triplet is a configuration error, never a
		// silent fall-back to whoever the ambient chain resolves to.
		return incompleteCredentialsProvider{message: "incomplete static AWS credentials: AWS_ACCESS_KEY_ID and AWS_SECRET_ACCESS_KEY must both be set (session token alone is not usable)"}
	}
	if !present {
		// No static credentials at all: resolve the ambient chain
		// (profile, SSO, IMDS) lazily instead of signing with empty
		// strings or falling back to anonymous credentials.
		return aws.NewCredentialsCache(ambientProvider{})
	}
	return credentials.NewStaticCredentialsProvider(keyID, secret, token)
}

type ambientProvider struct{}

func (ambientProvider) Retrieve(ctx context.Context) (aws.Credentials, error) {
	cfg, err := config.LoadDefaultConfig(ctx)
	if err != nil {
		return aws.Credentials{}, fmt.Errorf("load ambient AWS credentials: %w", err)
	}
	if cfg.Credentials == nil {
		return aws.Credentials{}, fmt.Errorf("no ambient AWS credentials found (profile, SSO, or IMDS)")
	}
	return cfg.Credentials.Retrieve(ctx)
}

func FlociCredentials(plane string) map[string]string {
	if plane != "floci" {
		return nil
	}
	return map[string]string{
		"AWS_ACCESS_KEY_ID":     "test",
		"AWS_SECRET_ACCESS_KEY": "test",
		"AWS_SESSION_TOKEN":     "",
	}
}
