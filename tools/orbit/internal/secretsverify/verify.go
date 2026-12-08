package secretsverify

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/secretsmanager"
	"github.com/aws/aws-sdk-go-v2/service/ssm"
	"github.com/aws/smithy-go"

	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/driver"
	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/manifest"
	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/values"
)

type SSMLister interface {
	GetParametersByPath(ctx context.Context, params *ssm.GetParametersByPathInput, optFns ...func(*ssm.Options)) (*ssm.GetParametersByPathOutput, error)
}

type SecretReader interface {
	DescribeSecret(ctx context.Context, params *secretsmanager.DescribeSecretInput, optFns ...func(*secretsmanager.Options)) (*secretsmanager.DescribeSecretOutput, error)
	GetSecretValue(ctx context.Context, params *secretsmanager.GetSecretValueInput, optFns ...func(*secretsmanager.Options)) (*secretsmanager.GetSecretValueOutput, error)
	DeleteSecret(ctx context.Context, params *secretsmanager.DeleteSecretInput, optFns ...func(*secretsmanager.Options)) (*secretsmanager.DeleteSecretOutput, error)
}

type Verifier struct {
	NewSSM     func(plane string, backend driver.Backend, env map[string]string) (SSMLister, error)
	NewSecrets func(plane string, backend driver.Backend, env map[string]string) (SecretReader, error)
	Resources  func(stackName string) []manifest.Resource
}

func New() *Verifier {
	return &Verifier{NewSSM: newSSM, NewSecrets: newSecrets}
}

func (v *Verifier) ForceDelete(ctx context.Context, plane string, backend driver.Backend, env map[string]string, secretName string) ([]string, error) {
	client, err := v.NewSecrets(plane, backend, env)
	if err != nil {
		return nil, err
	}
	_, err = client.DeleteSecret(ctx, &secretsmanager.DeleteSecretInput{
		SecretId:                   aws.String(secretName),
		ForceDeleteWithoutRecovery: aws.Bool(true),
	})
	if err != nil {
		if isNotFound(err) {
			return []string{fmt.Sprintf("note: secret %s is already gone", secretName)}, nil
		}
		return nil, fmt.Errorf("force-delete secret %s: %w", secretName, err)
	}
	return []string{fmt.Sprintf("force-deleted secret %s (no recovery window)", secretName)}, nil
}

func (v *Verifier) Verify(ctx context.Context, plane string, stack manifest.Stack, backend driver.Backend, env map[string]string, loaded values.Values) ([]string, error) {
	var blob *manifest.Resource
	var params *manifest.Resource
	for _, resource := range v.Resources(stack.Name) {
		switch resource.Type {
		case "secrets_blob":
			copy := resource
			blob = &copy
		case "ssm_parameters":
			copy := resource
			params = &copy
		}
	}
	if blob == nil && params == nil {
		return nil, nil
	}

	var notes []string
	var findings []string
	matched := 0

	if params != nil {
		rows, found, count, err := v.verifySSM(ctx, plane, backend, env, *params, loaded)
		notes = append(notes, rows...)
		findings = append(findings, found...)
		matched += count
		if err != nil {
			return notes, err
		}
	}
	if blob != nil {
		rows, found, count, err := v.verifyBlob(ctx, plane, backend, env, *blob, loaded)
		notes = append(notes, rows...)
		findings = append(findings, found...)
		matched += count
		if err != nil {
			return notes, err
		}
	}

	if len(findings) > 0 {
		return notes, fmt.Errorf("verify failed: %s", strings.Join(findings, "; "))
	}
	notes = append(notes, fmt.Sprintf("verify: seeded plane matches values (%d keys matched)", matched))
	return notes, nil
}

func (v *Verifier) LiveEmpty(ctx context.Context, plane string, stack manifest.Stack, backend driver.Backend, env map[string]string) (bool, error) {
	if v.Resources == nil {
		return false, fmt.Errorf("secrets verification is not wired")
	}
	var blobs []manifest.Resource
	var paramsList []manifest.Resource
	for _, resource := range v.Resources(stack.Name) {
		switch resource.Type {
		case "secrets_blob":
			blobs = append(blobs, resource)
		case "ssm_parameters":
			paramsList = append(paramsList, resource)
		}
	}
	if len(blobs) == 0 && len(paramsList) == 0 {
		return false, nil
	}
	for _, blob := range blobs {
		client, err := v.NewSecrets(plane, backend, env)
		if err != nil {
			return false, err
		}
		if _, err := client.DescribeSecret(ctx, &secretsmanager.DescribeSecretInput{SecretId: aws.String(blob.Name)}); err != nil {
			if isNotFound(err) {
				continue
			}
			return false, fmt.Errorf("describe secret %s: %w", blob.Name, err)
		}
		return false, nil
	}
	for _, params := range paramsList {
		client, err := v.NewSSM(plane, backend, env)
		if err != nil {
			return false, err
		}
		live, err := collectParameters(ctx, client, params.Name)
		if err != nil {
			return false, err
		}
		if len(live) > 0 {
			return false, nil
		}
	}
	return true, nil
}

func (v *Verifier) verifySSM(ctx context.Context, plane string, backend driver.Backend, env map[string]string, resource manifest.Resource, loaded values.Values) ([]string, []string, int, error) {
	prefix := resource.Name
	keys := resourceKeys(resource)
	expected := expectedSeeds(keys, loaded)

	client, err := v.NewSSM(plane, backend, env)
	if err != nil {
		return nil, nil, 0, err
	}
	live, err := collectParameters(ctx, client, prefix)
	if err != nil {
		return nil, nil, 0, err
	}

	var notes []string
	for _, leaf := range sortedKeys(live) {
		if _, ok := expected[leaf]; !ok {
			notes = append(notes, fmt.Sprintf("warning: extra ssm parameter %s%s", prefix, leaf))
		}
	}
	findings, rows := compareSeeds(expected, live, func(key, value string) string {
		return fmt.Sprintf("ssm %s%s len %d fp %s", prefix, key, len(value), values.Fingerprint(value))
	})
	notes = append(notes, rows...)
	for _, key := range keys {
		if _, ok := expected[key]; !ok {
			notes = append(notes, fmt.Sprintf("note: %s%s declared but has no value; not seeded", prefix, key))
		}
	}
	return notes, findings, len(rows), nil
}

func (v *Verifier) verifyBlob(ctx context.Context, plane string, backend driver.Backend, env map[string]string, resource manifest.Resource, loaded values.Values) ([]string, []string, int, error) {
	keys := resourceKeys(resource)
	expected := expectedSeeds(keys, loaded)

	client, err := v.NewSecrets(plane, backend, env)
	if err != nil {
		return nil, nil, 0, err
	}
	described, err := client.DescribeSecret(ctx, &secretsmanager.DescribeSecretInput{SecretId: aws.String(resource.Name)})
	if err != nil {
		if isNotFound(err) {
			return nil, []string{fmt.Sprintf("secret %s does not exist on this plane", resource.Name)}, 0, nil
		}
		return nil, nil, 0, fmt.Errorf("describe secret %s: %w", resource.Name, err)
	}

	var findings []string
	var notes []string
	if described.DeletedDate != nil {
		findings = append(findings, fmt.Sprintf("secret %s is scheduled for deletion (deleted %s)", resource.Name, described.DeletedDate.Format("2006-01-02")))
	}

	stored, err := collectBlob(ctx, client, resource.Name)
	if err != nil {
		return notes, findings, 0, err
	}
	if stored == nil {
		if len(expected) > 0 {
			var names []string
			for key := range expected {
				names = append(names, key)
			}
			slices.Sort(names)
			findings = append(findings, fmt.Sprintf("the blob for %s holds no version while values expect %s", resource.Name, strings.Join(names, ", ")))
		}
		return notes, findings, 0, nil
	}

	for _, key := range sortedKeys(stored) {
		if _, ok := expected[key]; !ok {
			notes = append(notes, fmt.Sprintf("warning: extra blob key %s in %s", key, resource.Name))
		}
	}
	blobFindings, rows := compareSeeds(expected, stored, func(key, value string) string {
		return fmt.Sprintf("secret %s len %d fp %s", key, len(value), values.Fingerprint(value))
	})
	notes = append(notes, rows...)
	findings = append(findings, blobFindings...)
	return notes, findings, len(rows), nil
}

func collectParameters(ctx context.Context, client SSMLister, prefix string) (map[string]string, error) {
	parameters := map[string]string{}
	var nextToken *string
	for page := 0; page < 100; page++ {
		output, err := client.GetParametersByPath(ctx, &ssm.GetParametersByPathInput{
			Path:           aws.String(prefix),
			WithDecryption: aws.Bool(true),
			NextToken:      nextToken,
		})
		if err != nil {
			return nil, fmt.Errorf("list parameters under %s: %w", prefix, err)
		}
		for _, parameter := range output.Parameters {
			name := aws.ToString(parameter.Name)
			parameters[strings.TrimPrefix(name, prefix)] = aws.ToString(parameter.Value)
		}
		nextToken = output.NextToken
		if nextToken == nil || *nextToken == "" {
			return parameters, nil
		}
	}
	return nil, fmt.Errorf("get-parameters-by-path pagination did not terminate after 100 pages under %s", prefix)
}

func collectBlob(ctx context.Context, client SecretReader, secretName string) (map[string]string, error) {
	output, err := client.GetSecretValue(ctx, &secretsmanager.GetSecretValueInput{SecretId: aws.String(secretName)})
	if err != nil {
		if isNotFound(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("read stored blob of %s: %w", secretName, err)
	}
	if output.SecretString == nil {
		return nil, nil
	}
	var blob map[string]string
	if err := json.Unmarshal([]byte(*output.SecretString), &blob); err != nil {
		return nil, fmt.Errorf("stored blob of %s is not JSON {key: value}: %w", secretName, err)
	}
	return blob, nil
}

func compareSeeds(expected, live map[string]string, row func(key, value string) string) ([]string, []string) {
	var findings []string
	var rows []string
	for _, key := range sortedKeys(expected) {
		liveValue, ok := live[key]
		if !ok {
			findings = append(findings, fmt.Sprintf("%s is missing from the live plane", key))
			continue
		}
		if values.Fingerprint(liveValue) != values.Fingerprint(expected[key]) {
			findings = append(findings, fmt.Sprintf("%s does not match values (expected fp %s)", key, values.Fingerprint(expected[key])))
			continue
		}
		rows = append(rows, row(key, liveValue))
	}
	return findings, rows
}

func expectedSeeds(keys []string, loaded values.Values) map[string]string {
	expected := map[string]string{}
	for _, key := range keys {
		if value := loaded[key]; value != "" {
			expected[key] = value
		}
	}
	return expected
}

func resourceKeys(resource manifest.Resource) []string {
	raw, ok := resource.Attributes["keys"]
	if !ok {
		return nil
	}
	list, ok := raw.([]any)
	if !ok {
		return nil
	}
	keys := make([]string, 0, len(list))
	for _, item := range list {
		if key, ok := item.(string); ok {
			keys = append(keys, key)
		}
	}
	return keys
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for key := range m {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	return keys
}

func isNotFound(err error) bool {
	var apiErr smithy.APIError
	if !errors.As(err, &apiErr) {
		return false
	}
	code := apiErr.ErrorCode()
	return code == "ResourceNotFoundException" || code == "ResourceNotFound"
}
