package engine_test

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/carrier"
	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/driver"
	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/engine"
	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/manifest"
	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/values"
)

const catalog = `version: 1
planes:
  aws: {}
  floci: {endpoint: http://localhost:4566}
defaults:
  region: ap-southeast-2
  inject:
    - {var: TF_VAR_service_slug, manifest: slug}
schema:
  resources:
    ssm_parameters:
      tf_var: ssm_parameters
      tf_var_shape: values
      attributes:
        keys: {type: list}
stacks:
  - name: infra
    slug: infra
    driver: terraform
  - name: webhook
    slug: webhook
    driver: terraform
    depends_on: [infra]
  - name: api
    slug: api
    driver: terraform
    resources:
      - type: ssm_parameters
        name: /api/
        attributes:
          keys: [QUEUE_URL]
    consumes:
      - {key: QUEUE_URL, stack: infra, output: queue_urls, item: q}
`

const ruleCatalog = `version: 1
planes:
  aws: {}
schema:
  resources:
    ssm_parameters:
      tf_var: ssm_parameters
      tf_var_shape: values
      attributes:
        keys: {type: list}
stacks:
  - name: api
    slug: api
    driver: terraform
    resources:
      - type: ssm_parameters
        name: /api/
        attributes:
          keys: [QUEUE_URL]
    rules:
      - {kind: min_length, key: QUEUE_URL, value: 16}
`

func emptySource(_ context.Context, _ manifest.Stack, _ values.LoadContext) (values.Values, error) {
	return values.Values{}, nil
}

func runner(m *manifest.Manifest, source values.ValueSource, d driver.Driver) *engine.Runner {
	return &engine.Runner{
		Manifest:    m,
		Resolver:    &values.Resolver{Sources: []values.ValueSource{source}},
		Driver:      d,
		Credentials: carrier.Basic{},
	}
}

func statusOf(results []engine.Result, name string) string {
	for _, result := range results {
		if result.Stack == name {
			return result.Status
		}
	}
	return ""
}

func TestRunOrdersByDependencies(t *testing.T) {
	m := loadManifest(t, catalog)
	d := &fakeDriver{}
	results, err := runner(m, values.SourceFunc(emptySource), d).Run(
		context.Background(), m.Stacks, "aws", "apply", "123",
	)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"infra", "api", "webhook"}
	got := calledStacks(d)
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("calls = %v, want %v", got, want)
		}
	}
	for _, result := range results {
		if result.Status != "applied" {
			t.Errorf("stack %s status = %s", result.Stack, result.Status)
		}
	}
}

func TestMissingValuesSkipsOnlyThatStack(t *testing.T) {
	m := loadManifest(t, catalog)
	source := values.SourceFunc(func(_ context.Context, stack manifest.Stack, _ values.LoadContext) (values.Values, error) {
		if stack.Name == "api" {
			return nil, fmt.Errorf("%w: api/.env", values.ErrMissingValues)
		}
		return values.Values{}, nil
	})
	d := &fakeDriver{}
	results, err := runner(m, source, d).Run(context.Background(), m.Stacks, "aws", "plan", "123")
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 3 {
		t.Fatalf("results = %d, want 3", len(results))
	}
	if statusOf(results, "api") != "skipped" {
		t.Errorf("api should be skipped: %s", statusOf(results, "api"))
	}
	if statusOf(results, "infra") != "planned" || statusOf(results, "webhook") != "planned" {
		t.Errorf("other stacks were not planned: %+v", results)
	}
	if len(d.calls) != 2 {
		t.Errorf("driver calls = %d, want 2", len(d.calls))
	}
}

func TestInvalidValuesSkipStack(t *testing.T) {
	m := loadManifest(t, ruleCatalog)
	source := values.SourceFunc(func(_ context.Context, _ manifest.Stack, _ values.LoadContext) (values.Values, error) {
		return values.Values{"QUEUE_URL": "short"}, nil
	})
	d := &fakeDriver{}
	results, err := runner(m, source, d).Run(context.Background(), m.Stacks, "aws", "apply", "123")
	if err != nil {
		t.Fatal(err)
	}
	if statusOf(results, "api") != "skipped" {
		t.Errorf("api status = %s, want skipped", statusOf(results, "api"))
	}
	if results[0].Err == nil {
		t.Error("skipped stack should carry the validation error")
	}
	if len(d.calls) != 0 {
		t.Errorf("driver should not run: %v", d.calls)
	}
}

func TestDestroyReversesOrder(t *testing.T) {
	m := loadManifest(t, catalog)
	d := &fakeDriver{}
	if _, err := runner(m, values.SourceFunc(emptySource), d).Run(
		context.Background(), m.Stacks, "aws", "destroy", "123",
	); err != nil {
		t.Fatal(err)
	}
	want := []string{"webhook", "api", "infra"}
	got := calledStacks(d)
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("calls = %v, want %v", got, want)
		}
	}
}

func TestFlociCredentialOverlay(t *testing.T) {
	m := loadManifest(t, catalog)
	d := &fakeDriver{}
	if _, err := runner(m, values.SourceFunc(emptySource), d).Run(
		context.Background(), m.Stacks, "floci", "plan", "000000000000",
	); err != nil {
		t.Fatal(err)
	}
	if d.calls[0].env["AWS_ACCESS_KEY_ID"] != "test" {
		t.Errorf("floci credentials were not injected: %v", d.calls[0].env)
	}
}

func TestCredentialFailureSkipsRun(t *testing.T) {
	m := loadManifest(t, catalog)
	d := &fakeDriver{}
	want := errors.New("no credentials")
	r := &engine.Runner{
		Manifest:    m,
		Resolver:    &values.Resolver{Sources: []values.ValueSource{values.SourceFunc(emptySource)}},
		Driver:      d,
		Credentials: &fakeCredentials{err: want},
	}
	results, err := r.Run(context.Background(), m.Stacks, "aws", "plan", "123")
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 1 || results[0].Status != "failed" {
		t.Fatalf("results = %+v", results)
	}
	if !errors.Is(results[0].Err, want) {
		t.Errorf("err = %v, want %v", results[0].Err, want)
	}
	if len(d.calls) != 0 {
		t.Errorf("driver should not run when credentials fail: %v", d.calls)
	}
}

func TestDriverFailureStops(t *testing.T) {
	m := loadManifest(t, catalog)
	d := &fakeDriver{failOn: "infra"}
	results, err := runner(m, values.SourceFunc(emptySource), d).Run(
		context.Background(), m.Stacks, "aws", "apply", "123",
	)
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 1 || results[0].Status != "failed" {
		t.Errorf("results = %+v", results)
	}
	if len(d.calls) != 1 {
		t.Errorf("driver calls = %d, want 1", len(d.calls))
	}
}
