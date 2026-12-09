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

type Row struct {
	Kind    string
	Key     string
	Name    string
	Prefix  string
	Status  string
	LiveLen int
	LiveFP  string
	Detail  string
}

func (v *Verifier) Verify(ctx context.Context, plane string, stack manifest.Stack, backend driver.Backend, env map[string]string, loaded values.Values) ([]string, error) {
	rows, err := v.VerifyReport(ctx, plane, stack, backend, env, loaded)
	if rows == nil {
		return nil, err
	}
	notes := FormatNotes(rows)
	if err != nil {
		return notes, err
	}
	matched := 0
	for _, row := range rows {
		if row.Status == "matched" {
			matched++
		}
	}
	notes = append(notes, fmt.Sprintf("verify: seeded plane matches values (%d keys matched)", matched))
	return notes, nil
}

func FormatNotes(rows []Row) []string {
	var notes []string
	for _, row := range rows {
		switch {
		case row.Status == "matched" && row.Kind == "ssm":
			notes = append(notes, fmt.Sprintf("ssm %s len %d fp %s", row.Name, row.LiveLen, row.LiveFP))
		case row.Status == "matched":
			notes = append(notes, fmt.Sprintf("secret %s len %d fp %s", row.Key, row.LiveLen, row.LiveFP))
		case row.Status == "extra" && row.Kind == "ssm":
			notes = append(notes, fmt.Sprintf("warning: extra ssm parameter %s", row.Name))
		case row.Status == "extra":
			notes = append(notes, fmt.Sprintf("warning: extra blob key %s in %s", row.Key, row.Prefix))
		case row.Status == "not seeded" && row.Kind == "ssm":
			notes = append(notes, fmt.Sprintf("note: %s declared but has no value; not seeded", row.Name))
		}
	}
	return notes
}

func (v *Verifier) VerifyReport(ctx context.Context, plane string, stack manifest.Stack, backend driver.Backend, env map[string]string, loaded values.Values) ([]Row, error) {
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

	var rows []Row
	var findings []string
	if params != nil {
		found, err := v.reportSSM(ctx, plane, backend, env, *params, loaded, &rows)
		findings = append(findings, found...)
		if err != nil {
			return rows, err
		}
	}
	if blob != nil {
		found, err := v.reportBlob(ctx, plane, backend, env, *blob, loaded, &rows)
		findings = append(findings, found...)
		if err != nil {
			return rows, err
		}
	}
	if len(findings) > 0 {
		return rows, fmt.Errorf("verify failed: %s", strings.Join(findings, "; "))
	}
	return rows, nil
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

func (v *Verifier) reportSSM(ctx context.Context, plane string, backend driver.Backend, env map[string]string, resource manifest.Resource, loaded values.Values, rows *[]Row) ([]string, error) {
	prefix := resource.Name
	keys := resourceKeys(resource)
	expected := expectedSeeds(keys, loaded)

	client, err := v.NewSSM(plane, backend, env)
	if err != nil {
		return nil, err
	}
	live, err := collectParameters(ctx, client, prefix)
	if err != nil {
		return nil, err
	}

	for _, leaf := range sortedKeys(live) {
		if _, ok := expected[leaf]; !ok {
			*rows = append(*rows, Row{
				Kind: "ssm", Prefix: prefix, Key: leaf, Name: prefix + leaf,
				Status: "extra", LiveLen: len(live[leaf]), LiveFP: values.Fingerprint(live[leaf]),
			})
		}
	}
	findings := compareRows("ssm", prefix, expected, live, rows)
	for _, key := range keys {
		if _, ok := expected[key]; !ok {
			*rows = append(*rows, Row{
				Kind: "ssm", Prefix: prefix, Key: key, Name: prefix + key, Status: "not seeded",
			})
		}
	}
	return findings, nil
}

func (v *Verifier) reportBlob(ctx context.Context, plane string, backend driver.Backend, env map[string]string, resource manifest.Resource, loaded values.Values, rows *[]Row) ([]string, error) {
	keys := resourceKeys(resource)
	expected := expectedSeeds(keys, loaded)

	client, err := v.NewSecrets(plane, backend, env)
	if err != nil {
		return nil, err
	}
	described, err := client.DescribeSecret(ctx, &secretsmanager.DescribeSecretInput{SecretId: aws.String(resource.Name)})
	if err != nil {
		if isNotFound(err) {
			for _, key := range sortedKeys(expected) {
				*rows = append(*rows, Row{
					Kind: "secret", Prefix: resource.Name, Key: key, Name: key, Status: "missing",
				})
			}
			return []string{fmt.Sprintf("secret %s does not exist on this plane", resource.Name)}, nil
		}
		return nil, fmt.Errorf("describe secret %s: %w", resource.Name, err)
	}

	var findings []string
	if described.DeletedDate != nil {
		date := described.DeletedDate.Format("2006-01-02")
		findings = append(findings, fmt.Sprintf("secret %s is scheduled for deletion (deleted %s)", resource.Name, date))
		*rows = append(*rows, Row{
			Kind: "secret", Prefix: resource.Name, Key: resource.Name, Name: resource.Name,
			Status: "scheduled deletion", Detail: date,
		})
	}

	stored, err := collectBlob(ctx, client, resource.Name)
	if err != nil {
		return findings, err
	}
	if stored == nil {
		if len(expected) > 0 {
			var names []string
			for key := range expected {
				names = append(names, key)
			}
			slices.Sort(names)
			findings = append(findings, fmt.Sprintf("the blob for %s holds no version while values expect %s", resource.Name, strings.Join(names, ", ")))
			for _, key := range names {
				*rows = append(*rows, Row{
					Kind: "secret", Prefix: resource.Name, Key: key, Name: key, Status: "missing",
				})
			}
		}
		appendNotSeeded(rows, "secret", resource.Name, keys, expected)
		return findings, nil
	}

	for _, key := range sortedKeys(stored) {
		if _, ok := expected[key]; !ok {
			*rows = append(*rows, Row{
				Kind: "secret", Prefix: resource.Name, Key: key, Name: key,
				Status: "extra", LiveLen: len(stored[key]), LiveFP: values.Fingerprint(stored[key]),
			})
		}
	}
	findings = append(findings, compareRows("secret", resource.Name, expected, stored, rows)...)
	appendNotSeeded(rows, "secret", resource.Name, keys, expected)
	return findings, nil
}

func appendNotSeeded(rows *[]Row, kind, prefix string, keys []string, expected map[string]string) {
	for _, key := range keys {
		if _, ok := expected[key]; !ok {
			name := key
			if kind == "ssm" {
				name = prefix + key
			}
			*rows = append(*rows, Row{Kind: kind, Prefix: prefix, Key: key, Name: name, Status: "not seeded"})
		}
	}
}

func compareRows(kind, prefix string, expected, live map[string]string, rows *[]Row) []string {
	var findings []string
	for _, key := range sortedKeys(expected) {
		row := Row{Kind: kind, Prefix: prefix, Key: key, Name: key}
		if kind == "ssm" {
			row.Name = prefix + key
		}
		liveValue, ok := live[key]
		switch {
		case !ok:
			row.Status = "missing"
			findings = append(findings, fmt.Sprintf("%s is missing from the live plane", key))
		case values.Fingerprint(liveValue) != values.Fingerprint(expected[key]):
			row.Status = "mismatch"
			row.LiveLen = len(liveValue)
			row.LiveFP = values.Fingerprint(liveValue)
			findings = append(findings, fmt.Sprintf("%s does not match values (expected fp %s)", key, values.Fingerprint(expected[key])))
		default:
			row.Status = "matched"
			row.LiveLen = len(liveValue)
			row.LiveFP = values.Fingerprint(liveValue)
		}
		*rows = append(*rows, row)
	}
	return findings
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
