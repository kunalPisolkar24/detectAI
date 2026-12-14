package carrier_test

import (
	"strings"
	"testing"

	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/carrier"
	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/manifest"
)

const policyCatalog = `version: 1
project: detectai
defaults:
  region: ap-southeast-2
  seeder_policy: [state_bucket]
policies:
  state_bucket:
    - sid: StateBucket
      actions: [s3:PutObject]
      resources: ["arn:aws:s3:::${bucket}/*"]
  queue:
    - sid: Queue
      actions: [sqs:CreateQueue]
      resources: ["arn:aws:sqs:${region}:${account}:${resources:sqs_queue}"]
    - sid: Empty
      actions: [sqs:DeleteQueue]
      resources: ["arn:aws:sqs:${region}:${account}:${resources:secrets_blob}"]
schema:
  resources:
    sqs_queue:
      tf_module: queues
      tf_var: queues
      attributes:
        name: {type: string, required: true}
    secrets_blob:
      tf_var: blob
      tf_var_shape: values
      attributes:
        keys: {type: list, required: true}
layers:
  - name: infra
    stacks:
      - name: svc
        slug: svc
        driver: terraform
        seeder_role: detectai-svc-seeder
        seeder_policy: [queue]
    components:
      - id: svc-queues
        stack: svc
        resources:
          - type: sqs_queue
            name: events.fifo
          - type: sqs_queue
            name: events_dlq.fifo
`

func TestBuildPolicySubstitutesPlaceholders(t *testing.T) {
	m := loadPolicyCatalog(t, policyCatalog)
	policy, err := carrier.BuildPolicy(m, m.Stacks[0], "123456789012", "ap-southeast-2")
	if err != nil {
		t.Fatal(err)
	}
	statements := policy["Statement"].([]map[string]any)
	if len(statements) != 2 {
		t.Fatalf("statements = %d, want 2", len(statements))
	}
	state := statements[0]["Resource"].([]string)[0]
	if state != "arn:aws:s3:::detectai-svc-tfstate-123456789012/*" {
		t.Errorf("state resource = %q", state)
	}
	queue := statements[1]["Resource"].([]string)
	if len(queue) != 2 || queue[0] != "arn:aws:sqs:ap-southeast-2:123456789012:events.fifo" {
		t.Errorf("queue resources = %v", queue)
	}
	if statements[1]["Sid"] != "Queue" || statements[1]["Effect"] != "Allow" {
		t.Errorf("statement = %v", statements[1])
	}
}

func TestBuildPolicySkipsStatementsWithNoResources(t *testing.T) {
	m := loadPolicyCatalog(t, policyCatalog)
	policy, err := carrier.BuildPolicy(m, m.Stacks[0], "123456789012", "ap-southeast-2")
	if err != nil {
		t.Fatal(err)
	}
	statements := policy["Statement"].([]map[string]any)
	for _, statement := range statements {
		if statement["Sid"] == "Empty" {
			t.Error("statement with no declared resources should be skipped")
		}
	}
}

func TestBuildPolicyUsesStackRegionOverride(t *testing.T) {
	m := loadPolicyCatalog(t, policyCatalog)
	stack := m.Stacks[0]
	stack.Region = "us-east-1"
	policy, err := carrier.BuildPolicy(m, stack, "123456789012", "ap-southeast-2")
	if err != nil {
		t.Fatal(err)
	}
	// BuildPolicy takes region as an argument; the caller resolves the override.
	statements := policy["Statement"].([]map[string]any)
	if got := statements[1]["Resource"].([]string)[0]; !strings.Contains(got, "ap-southeast-2") {
		t.Errorf("resource = %q, region should come from the caller", got)
	}
}

func TestBuildPolicyExpandsProject(t *testing.T) {
	content := strings.Replace(policyCatalog, "project: detectai", "project: otherproj", 1)
	content = strings.Replace(content, `"arn:aws:s3:::${bucket}/*"`, `"arn:aws:s3:::${project}/${slug}/tfstate/${account}/*"`, 1)
	m := loadPolicyCatalog(t, content)
	policy, err := carrier.BuildPolicy(m, m.Stacks[0], "123456789012", "ap-southeast-2")
	if err != nil {
		t.Fatal(err)
	}
	statements := policy["Statement"].([]map[string]any)
	state := statements[0]["Resource"].([]string)[0]
	if state != "arn:aws:s3:::otherproj/svc/tfstate/123456789012/*" {
		t.Errorf("state resource = %q, want the otherproj bucket", state)
	}
}

func TestBuildPolicyRejectsMultipleResourceTokens(t *testing.T) {
	m := &manifest.Manifest{
		Policies: map[string][]manifest.PolicyStatement{
			"bad": {{
				Sid:     "Bad",
				Actions: []string{"sqs:CreateQueue"},
				Resources: []string{
					"arn:aws:sqs:${resources:sqs_queue}:${resources:sqs_queue}",
				},
			}},
		},
	}
	stack := manifest.Stack{Name: "svc", Slug: "svc", SeederPolicy: []string{"bad"}}
	if _, err := carrier.BuildPolicy(m, stack, "123456789012", "ap-southeast-2"); err == nil {
		t.Fatal("expected an error for multiple resource tokens")
	}
}
