package carrier_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/carrier"
	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/manifest"
)

func repositoryManifest(t *testing.T) *manifest.Manifest {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	var path string
	for {
		candidate := filepath.Join(dir, "orbit.yaml")
		if _, err := os.Stat(candidate); err == nil {
			path = candidate
			break
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("orbit.yaml not found above the test directory")
		}
		dir = parent
	}
	m, err := manifest.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func stackNamed(t *testing.T, m *manifest.Manifest, name string) manifest.Stack {
	t.Helper()
	for _, stack := range m.Stacks {
		if stack.Name == name {
			return stack
		}
	}
	t.Fatalf("stack %q is missing from the catalog", name)
	return manifest.Stack{}
}

func allResources(policy map[string]any) []string {
	out := []string{}
	for _, statement := range policy["Statement"].([]map[string]any) {
		out = append(out, statement["Resource"].([]string)...)
	}
	return out
}

func TestSharedPolicyExpandsPerStackResources(t *testing.T) {
	m := repositoryManifest(t)
	chats, err := carrier.BuildPolicy(m, stackNamed(t, m, "chats"), "123456789012", "ap-southeast-2")
	if err != nil {
		t.Fatal(err)
	}
	inference, err := carrier.BuildPolicy(m, stackNamed(t, m, "inference"), "123456789012", "ap-southeast-2")
	if err != nil {
		t.Fatal(err)
	}

	chatsResources := strings.Join(allResources(chats), "\n")
	inferenceResources := strings.Join(allResources(inference), "\n")
	chatsSecret := "arn:aws:secretsmanager:ap-southeast-2:123456789012:secret:detectai/chats/secrets-*"
	inferenceSecret := "arn:aws:secretsmanager:ap-southeast-2:123456789012:secret:detectai/inference/secrets-*"

	if !strings.Contains(chatsResources, chatsSecret) {
		t.Errorf("chats policy does not grant its own secret:\n%s", chatsResources)
	}
	if !strings.Contains(inferenceResources, inferenceSecret) {
		t.Errorf("inference policy does not grant its own secret:\n%s", inferenceResources)
	}
	if strings.Contains(chatsResources, inferenceSecret) {
		t.Errorf("chats policy leaked the inference secret:\n%s", chatsResources)
	}
	if strings.Contains(inferenceResources, chatsSecret) {
		t.Errorf("inference policy leaked the chats secret:\n%s", inferenceResources)
	}
}

func TestRepositoryPoliciesBuildRealARNs(t *testing.T) {
	m := repositoryManifest(t)
	for _, tc := range []struct {
		stack string
		want  []string
	}{
		{"chats", []string{
			"arn:aws:s3:::detectai-chats-tfstate-123456789012/*",
			"arn:aws:secretsmanager:ap-southeast-2:123456789012:secret:detectai/chats/secrets-*",
			"arn:aws:ssm:ap-southeast-2:123456789012:parameter/detectai/chats/*",
		}},
		{"infra", []string{
			"arn:aws:sqs:ap-southeast-2:123456789012:payment_events.fifo",
			"arn:aws:elasticache:ap-southeast-2:123456789012:serverlesscache:detectai-dev-cache",
			"arn:aws:rds:ap-southeast-2:123456789012:cluster:detectai-dev-users",
			"arn:aws:rds:ap-southeast-2:123456789012:db:detectai-dev-users-reader-*",
		}},
	} {
		t.Run(tc.stack, func(t *testing.T) {
			policy, err := carrier.BuildPolicy(m, stackNamed(t, m, tc.stack), "123456789012", "ap-southeast-2")
			if err != nil {
				t.Fatal(err)
			}
			resources := strings.Join(allResources(policy), "\n")
			for _, want := range tc.want {
				if !strings.Contains(resources, want) {
					t.Errorf("policy does not grant %q:\n%s", want, resources)
				}
			}
		})
	}
}
