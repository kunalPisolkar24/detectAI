package component_test

import (
	"reflect"
	"testing"

	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/carrier"
	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/component"
)

func TestRepositoryLayerOrderAndStamps(t *testing.T) {
	m := repositoryManifest(t)
	want := []string{"infra", "secrets", "deployment", "observability"}
	if len(m.Layers) != len(want) {
		t.Fatalf("layers = %d, want %d", len(m.Layers), len(want))
	}
	for i, layer := range m.Layers {
		if layer.Name != want[i] {
			t.Errorf("layer[%d] = %q, want %q", i, layer.Name, want[i])
		}
	}
	for _, item := range m.Components {
		found := false
		for _, layer := range m.Layers {
			if layer.Name == item.Layer {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("component %q has unknown layer %q", item.ID, item.Layer)
		}
		wantPlanes := map[string][]string{
			"infra":         {},
			"secrets":       {"floci", "aws"},
			"deployment":    {"dev"},
			"observability": {"floci", "aws"},
		}[item.Layer]
		if !reflect.DeepEqual(item.Planes, wantPlanes) {
			t.Errorf("component %q planes = %v, want %v", item.ID, item.Planes, wantPlanes)
		}
	}
}

func TestRepositoryLayerDefaults(t *testing.T) {
	m := repositoryManifest(t)
	injectCount := map[string]int{"infra": 15, "chats": 6, "observability": 5, "workers": 6}
	for name, want := range injectCount {
		stack, ok := m.StackNamed(name)
		if !ok {
			t.Fatalf("stack %q not found", name)
		}
		if len(stack.Inject) != want {
			t.Errorf("stack %q inject = %d, want %d", name, len(stack.Inject), want)
		}
	}
	chats, _ := m.StackNamed("chats")
	if chats.RecoveryWindow != 30 {
		t.Errorf("chats recovery window = %d, want 30", chats.RecoveryWindow)
	}
	infra, _ := m.StackNamed("infra")
	if infra.RecoveryWindow != 0 {
		t.Errorf("infra recovery window = %d, want 0", infra.RecoveryWindow)
	}
}

func TestRepositoryGlobalInjectAppliesToEveryLayer(t *testing.T) {
	m := repositoryManifest(t)
	for _, name := range []string{"infra", "chats", "observability"} {
		stack, ok := m.StackNamed(name)
		if !ok {
			t.Fatalf("stack %q not found", name)
		}
		found := map[string]bool{}
		for _, rule := range stack.Inject {
			found[rule.Var] = true
		}
		if !found["TF_VAR_aws_region"] {
			t.Errorf("stack %q missing global aws region rule", name)
		}
		if !found["TF_VAR_service_slug"] {
			t.Errorf("stack %q missing global service slug rule", name)
		}
	}
}

func TestRepositorySharedPolicyResolvesPerStack(t *testing.T) {
	m := repositoryManifest(t)
	chats, _ := m.StackNamed("chats")
	webhook, _ := m.StackNamed("payment-webhook")
	chatsPolicy, err := carrier.BuildPolicy(m, chats, "123456789012", "ap-southeast-2")
	if err != nil {
		t.Fatal(err)
	}
	webhookPolicy, err := carrier.BuildPolicy(m, webhook, "123456789012", "ap-southeast-2")
	if err != nil {
		t.Fatal(err)
	}
	wantChats := "arn:aws:secretsmanager:ap-southeast-2:123456789012:secret:detectai/chats/secrets-*"
	wantWebhook := "arn:aws:secretsmanager:ap-southeast-2:123456789012:secret:detectai/payment-webhook/secrets-*"
	if !containsString(statementResources(chatsPolicy), wantChats) {
		t.Errorf("chats policy missing %q", wantChats)
	}
	if !containsString(statementResources(webhookPolicy), wantWebhook) {
		t.Errorf("webhook policy missing %q", wantWebhook)
	}
	if containsString(statementResources(chatsPolicy), wantWebhook) {
		t.Error("chats policy contains the webhook secret ARN")
	}
}

func TestRepositoryInfraModulesResolveForTargets(t *testing.T) {
	m := repositoryManifest(t)
	want := map[string]string{"db": "aurora", "cache": "elasticache", "queue": "queues", "mongo": "atlas"}
	for id, module := range want {
		item, ok := m.ComponentNamed(id)
		if !ok {
			t.Fatalf("component %q not found", id)
		}
		if len(item.Resources) == 0 {
			t.Fatalf("component %q has no resources", id)
		}
		for _, resource := range item.Resources {
			schema, known := m.Schema.Resources[resource.Type]
			if !known || schema.TFModule != module {
				t.Errorf("%s resource %s maps to module %q, want %q", id, resource.Type, schema.TFModule, module)
			}
		}
	}
}

func TestRepositoryDeploymentDependenciesFromComponentConsumes(t *testing.T) {
	m := repositoryManifest(t)
	g := component.New(m)
	want := map[string][]string{
		"chats":           {"cache", "mongo"},
		"payment-webhook": {"queue"},
		"users":           {"cache", "db"},
		"scheduler":       {"users"},
		"workers":         {"queue", "users"},
	}
	for id, expected := range want {
		item, ok := m.ComponentNamed(id)
		if !ok {
			t.Fatalf("component %q not found", id)
		}
		if got := g.Dependencies(item); !reflect.DeepEqual(got, expected) {
			t.Errorf("%s deps = %v, want %v", id, got, expected)
		}
	}
	for _, item := range m.Components {
		if item.Layer == "secrets" && len(g.Dependencies(item)) != 0 {
			t.Errorf("secrets component %q has dependencies", item.ID)
		}
	}
}

func statementResources(policy map[string]any) []string {
	var out []string
	statements, _ := policy["Statement"].([]map[string]any)
	for _, statement := range statements {
		resources, _ := statement["Resource"].([]string)
		out = append(out, resources...)
	}
	return out
}

func containsString(items []string, want string) bool {
	for _, item := range items {
		if item == want {
			return true
		}
	}
	return false
}
