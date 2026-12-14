package manifest_test

import (
	"strings"
	"testing"

	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/manifest"
)

const hardeningBase = `version: 1
project: detectai
planes: {aws: {}, floci: {}}
defaults: {region: ap-southeast-2}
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
        optional_keys: {type: list}
layers:
  - name: infra
    stacks:
      - {name: infra, slug: infra, driver: terraform}
    components:
      - id: queue
        stack: infra
        resources: [{type: sqs_queue, name: events}]
        provides: [queue_urls]
  - name: secrets
    stacks:
      - {name: svc, slug: svc, driver: terraform}
    components:
      - id: svc-secrets
        stack: svc
        resources:
          - type: secrets_blob
            name: blob
            attributes: {keys: [API_KEY, HF_TOKEN], optional_keys: [HF_TOKEN]}
`

func mutate(t *testing.T, content, from, to string) string {
	t.Helper()
	if !strings.Contains(content, from) {
		t.Fatalf("mutation anchor %q not found", from)
	}
	return strings.Replace(content, from, to, 1)
}

func expectInvalid(t *testing.T, name, content, want string) {
	t.Helper()
	path := writeManifest(t, t.TempDir(), name+".yaml", content)
	_, err := manifest.Load(path)
	if err == nil {
		t.Fatalf("%s: expected validation error containing %q, got nil", name, want)
	}
	if !strings.Contains(err.Error(), want) {
		t.Errorf("%s: err = %q, want substring %q", name, err.Error(), want)
	}
}

func TestEmptyRefValueIsNotAReference(t *testing.T) {
	content := mutate(t, hardeningBase,
		"name: {type: string, required: true}",
		"name: {type: string, required: true}\n        dlq: {type: string, ref: sqs_queue}")
	content = mutate(t, content,
		"resources: [{type: sqs_queue, name: events}]",
		"resources:\n          - type: sqs_queue\n            name: events\n            attributes: {dlq: \"\"}")
	path := writeManifest(t, t.TempDir(), "emptyref.yaml", content)
	loadOrFatal(t, path)
}

func TestHardeningBaseIsValid(t *testing.T) {
	path := writeManifest(t, t.TempDir(), "base.yaml", hardeningBase)
	loadOrFatal(t, path)
}

func TestHardeningCases(t *testing.T) {
	blobAttrs := "attributes: {keys: [API_KEY, HF_TOKEN], optional_keys: [HF_TOKEN]}"
	cases := []struct{ name, content, want string }{
		{
			"stack_inject_unvalidated",
			mutate(t, hardeningBase, `{name: infra, slug: infra, driver: terraform}`,
				`{name: infra, slug: infra, driver: terraform, inject: [{var: X, manifest: nope, format: nope}]}`),
			"unknown source",
		},
		{
			"unknown_rule_kind",
			mutate(t, hardeningBase, blobAttrs, blobAttrs+"\n        rules:\n          - {kind: min_lenght, key: API_KEY, value: 16}"),
			"unknown rule kind",
		},
		{
			"optional_vs_unconditional_min_length",
			mutate(t, hardeningBase, blobAttrs, blobAttrs+"\n        rules:\n          - {kind: min_length, key: HF_TOKEN, value: 16}"),
			"declared optional",
		},
		{
			"optional_not_subset",
			mutate(t, hardeningBase, "optional_keys: [HF_TOKEN]", "optional_keys: [NOPE]"),
			"not declared in this resource's keys",
		},
		{
			"duplicate_tf_var",
			mutate(t, hardeningBase, "tf_var: blob", "tf_var: queues"),
			"also used by resource type",
		},
		{
			"duplicate_resource_across_components",
			mutate(t, hardeningBase, "provides: [queue_urls]",
				"provides: [queue_urls]\n      - id: queue2\n        stack: infra\n        resources: [{type: sqs_queue, name: events}]"),
			"duplicate sqs_queue resource",
		},
		{
			"unknown_attribute",
			mutate(t, hardeningBase, "resources: [{type: sqs_queue, name: events}]",
				"resources:\n          - type: sqs_queue\n            name: events\n            attributes: {bogus: 1}"),
			"unknown attribute",
		},
		{
			"unknown_schema_type",
			mutate(t, hardeningBase, "name: {type: string, required: true}", "name: {type: integer, required: true}"),
			"not a known field type",
		},
		{
			"unknown_driver",
			mutate(t, hardeningBase, "driver: terraform", "driver: terrafom"),
			"not a known driver",
		},
		{
			"binding_stack_mismatch",
			mutate(t, hardeningBase, blobAttrs, blobAttrs+"\n        consumes:\n          - {key: API_KEY, stack: svc, output: queue_urls, item: events}"),
			"not provided by any component in stack",
		},
		{
			"dependency_cycle",
			hardeningBase + "  - name: deployment\n    components:\n      - {id: a, stack: infra, depends_on: [b]}\n      - {id: b, stack: infra, depends_on: [a]}\n",
			"dependency cycle",
		},
		{
			"second_document",
			hardeningBase + "---\nversion: 99\n",
			"multiple YAML documents",
		},
		{
			"malformed_policy_token",
			mutate(t,
				mutate(t, hardeningBase, "schema:", "policies:\n  p1:\n    - {sid: S, actions: [sqs:CreateQueue], resources: [\"arn:aws:sqs:${region}:${account}:${resources:SQS_QUEUE}\"]}\nschema:"),
				`{name: infra, slug: infra, driver: terraform}`,
				`{name: infra, slug: infra, driver: terraform, seeder_policy: [p1]}`),
			"malformed resource placeholder",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			expectInvalid(t, tc.name, tc.content, tc.want)
		})
	}
}
