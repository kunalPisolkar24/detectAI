package inject_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/inject"
	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/manifest"
	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/values"
)

func repositoryManifest(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		candidate := filepath.Join(dir, "orbit.yaml")
		if _, err := os.Stat(candidate); err == nil {
			return candidate
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("orbit.yaml not found above the test directory")
		}
		dir = parent
	}
}

func jsonUnmarshal(raw string, target any) error {
	return json.Unmarshal([]byte(raw), target)
}

func TestRepositoryStackInjection(t *testing.T) {
	m, err := manifest.Load(repositoryManifest(t))
	if err != nil {
		t.Fatal(err)
	}
	var webhook manifest.Stack
	for _, stack := range m.Stacks {
		if stack.Name == "payment-webhook" {
			webhook = stack
		}
	}
	loaded := values.Values{
		"PADDLE_WEBHOOK_SECRET": "abcdefghijklmnop",
		"NEW_RELIC_LICENSE_KEY": "0123456789abcdef",
		"QUEUE_URL":             "https://sqs.example/queue",
		"PORT":                  "8080",
		"DRAIN_TIMEOUT":         "30s",
		"MAX_BODY_BYTES":        "1048576",
		"PUBLISH_BUDGET":        "5s",
	}
	result, err := inject.Build(m, webhook, loaded, "aws", "123456789012")
	if err != nil {
		t.Fatal(err)
	}

	if result.Env["TF_VAR_service_slug"] != "payment-webhook" {
		t.Errorf("service slug = %q", result.Env["TF_VAR_service_slug"])
	}
	if result.Env["TF_VAR_secret_recovery_window"] != "30" {
		t.Errorf("recovery window = %q", result.Env["TF_VAR_secret_recovery_window"])
	}
	var blob, config map[string]any
	if err := jsonUnmarshal(result.Env["TF_VAR_blob"], &blob); err != nil {
		t.Fatal(err)
	}
	if err := jsonUnmarshal(result.Env["TF_VAR_ssm_parameters"], &config); err != nil {
		t.Fatal(err)
	}
	if blob["PADDLE_WEBHOOK_SECRET"] != "abcdefghijklmnop" {
		t.Errorf("blob = %v", blob)
	}
	if config["QUEUE_URL"] != "https://sqs.example/queue" {
		t.Errorf("config = %v", config)
	}
	if result.Backend.Bucket != "detectai-payment-webhook-tfstate-123456789012" {
		t.Errorf("bucket = %q", result.Backend.Bucket)
	}
}

func TestRepositoryInfraOnFlociSkipsAtlas(t *testing.T) {
	m, err := manifest.Load(repositoryManifest(t))
	if err != nil {
		t.Fatal(err)
	}
	var infra manifest.Stack
	for _, stack := range m.Stacks {
		if stack.Name == "infra" {
			infra = stack
		}
	}
	infraValues := values.Values{
		"CACHE_SUBNET_IDS":         "subnet-cache",
		"CACHE_SECURITY_GROUP_IDS": "sg-cache",
		"DB_MASTER_USERNAME":       "orbit",
		"DB_MASTER_PASSWORD":       "orbit-password",
		"DB_SUBNET_IDS":            "subnet-db",
		"DB_SECURITY_GROUP_IDS":    "sg-db",
	}
	result, err := inject.Build(m, infra, infraValues, "floci", "000000000000")
	if err != nil {
		t.Fatal(err)
	}
	if got := result.Env["TF_VAR_atlas_clusters"]; got != "{}" {
		t.Errorf("atlas ledger on floci = %q, want {}", got)
	}
	if got := result.Env["TF_VAR_emulator_endpoint"]; got != "http://localhost:4566" {
		t.Errorf("emulator endpoint = %q", got)
	}

	var chats manifest.Stack
	for _, stack := range m.Stacks {
		if stack.Name == "chats" {
			chats = stack
		}
	}
	chatsValues := values.Values{
		"API_KEY": "fixture", "MONGO_URI": "mongodb://example", "NEW_RELIC_LICENSE_KEY": "fixture",
		"PORT": "8080", "DRAIN_TIMEOUT": "30s", "MONGO_DATABASE": "chats", "REDIS_ENDPOINT": "redis:6379",
		"RATE_LIMIT_READ_MAX": "100", "RATE_LIMIT_CREATE_MAX": "10", "RATE_LIMIT_WRITE_MAX": "100", "LOCK_TTL": "30s",
	}
	secrets, err := inject.Build(m, chats, chatsValues, "floci", "000000000000")
	if err != nil {
		t.Fatal(err)
	}
	if got := secrets.Env["TF_VAR_secret_recovery_window"]; got != "0" {
		t.Errorf("recovery window on floci = %q, want 0", got)
	}
}

func TestRepositoryInfraOptionalListsDefaultEmpty(t *testing.T) {
	m, err := manifest.Load(repositoryManifest(t))
	if err != nil {
		t.Fatal(err)
	}
	var infra manifest.Stack
	for _, stack := range m.Stacks {
		if stack.Name == "infra" {
			infra = stack
		}
	}
	// The subnet/security-group list values are optional (terraform
	// defaults them to []), so omitting them must not fail the build.
	infraValues := values.Values{
		"DB_MASTER_USERNAME": "orbit",
		"DB_MASTER_PASSWORD": "orbit-password",
	}
	result, err := inject.Build(m, infra, infraValues, "floci", "000000000000")
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{
		"TF_VAR_cache_subnet_ids",
		"TF_VAR_cache_security_group_ids",
		"TF_VAR_db_subnet_ids",
		"TF_VAR_db_security_group_ids",
	} {
		if got := result.Env[key]; got != "[]" {
			t.Errorf("%s = %q, want []", key, got)
		}
	}
}
