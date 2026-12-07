package secretsverify

import (
	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/secretsmanager"
	"github.com/aws/aws-sdk-go-v2/service/ssm"

	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/carrier"
	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/driver"
)

func config(plane string, backend driver.Backend, env map[string]string) aws.Config {
	return aws.Config{
		Region:      backend.Region,
		Credentials: carrier.EnvCredentials(plane, env),
	}
}

func newSSM(plane string, backend driver.Backend, env map[string]string) (SSMLister, error) {
	var opts []func(*ssm.Options)
	if backend.Endpoint != "" {
		opts = append(opts, func(o *ssm.Options) {
			o.BaseEndpoint = aws.String(backend.Endpoint)
		})
	}
	return ssm.NewFromConfig(config(plane, backend, env), opts...), nil
}

func newSecrets(plane string, backend driver.Backend, env map[string]string) (SecretReader, error) {
	var opts []func(*secretsmanager.Options)
	if backend.Endpoint != "" {
		opts = append(opts, func(o *secretsmanager.Options) {
			o.BaseEndpoint = aws.String(backend.Endpoint)
		})
	}
	return secretsmanager.NewFromConfig(config(plane, backend, env), opts...), nil
}
