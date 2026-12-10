package outputs_test

import (
	"context"
	"errors"
	"io"
	"strings"
	"sync"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/smithy-go"

	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/driver"
	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/outputs"
)

type fakeStateClient struct {
	mu      sync.Mutex
	body    string
	err     error
	calls   int
	buckets []string
	keys    []string
}

func (f *fakeStateClient) GetObject(_ context.Context, params *s3.GetObjectInput, _ ...func(*s3.Options)) (*s3.GetObjectOutput, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	f.buckets = append(f.buckets, aws.ToString(params.Bucket))
	f.keys = append(f.keys, aws.ToString(params.Key))
	if f.err != nil {
		return nil, f.err
	}
	return &s3.GetObjectOutput{Body: io.NopCloser(strings.NewReader(f.body))}, nil
}

const stateJSON = `{
  "version": 4,
  "outputs": {
    "queue_urls": {"value": {"payment_events.fifo": "http://localhost:9324/queue"}},
    "cache_endpoint_urls": {"value": {"detectai-dev-cache": "redis://localhost:6379"}},
    "cache_fabric": {"value": {"detectai-dev-cache": {"name": "detectai-dev-cache", "max_data_storage_gb": 5}}},
    "db_ports": {"value": {"detectai-dev-users": 5432}}
  }
}`

func stateProvider(client *fakeStateClient) *outputs.StateProvider {
	return &outputs.StateProvider{
		Manifest: testCatalog(),
		NewClient: func(string, driver.Backend) (outputs.StateReader, error) {
			return client, nil
		},
	}
}

func TestStateLookupResolvesAndCaches(t *testing.T) {
	client := &fakeStateClient{body: stateJSON}
	provider := stateProvider(client)
	ctx := context.Background()

	value, found, err := provider.Lookup(ctx, "floci", "000000000000", "infra", "queue_urls", "payment_events.fifo")
	if err != nil {
		t.Fatal(err)
	}
	if !found || value != "http://localhost:9324/queue" {
		t.Fatalf("lookup = %q, %t", value, found)
	}
	if _, _, err := provider.Lookup(ctx, "floci", "000000000000", "infra", "cache_endpoint_urls", "detectai-dev-cache"); err != nil {
		t.Fatal(err)
	}
	if client.calls != 1 {
		t.Errorf("state reads = %d, want 1 (cached)", client.calls)
	}
	if len(client.buckets) != 1 || client.buckets[0] != "detectai-infra-tfstate-000000000000" {
		t.Errorf("bucket = %v, want the infra floci bucket", client.buckets)
	}
	if len(client.keys) != 1 || client.keys[0] != "infra/floci/terraform.tfstate" {
		t.Errorf("key = %v, want the floci state key", client.keys)
	}
}

func TestStateLookupRejectsNonMapOutputs(t *testing.T) {
	provider := stateProvider(&fakeStateClient{body: stateJSON})
	ctx := context.Background()

	for _, tc := range []struct{ output, item string }{
		{"cache_fabric", "detectai-dev-cache"},
		{"db_ports", "detectai-dev-users"},
	} {
		_, found, err := provider.Lookup(ctx, "aws", "123456789012", "infra", tc.output, tc.item)
		if err == nil {
			t.Fatalf("%s: expected a shape error, got found=%v", tc.output, found)
		}
		if found {
			t.Errorf("%s lookup should not be found", tc.output)
		}
	}

	_, found, err := provider.Lookup(ctx, "aws", "123456789012", "infra", "queue_urls", "missing")
	if err != nil {
		t.Fatalf("queue_urls/missing: err = %v, want unavailable", err)
	}
	if found {
		t.Error("queue_urls/missing lookup should be unavailable")
	}

	_, found, err = provider.Lookup(ctx, "aws", "123456789012", "infra", "atlas_connection_uris", "no-such-item")
	if err != nil {
		t.Fatalf("atlas_connection_uris/no-such-item: err = %v, want unavailable", err)
	}
	if found {
		t.Error("atlas_connection_uris/no-such-item lookup should be unavailable")
	}
}

func TestStateLookupMissingBucketIsUnavailable(t *testing.T) {
	client := &fakeStateClient{err: &smithy.GenericAPIError{Code: "NoSuchBucket", Message: "not found"}}
	provider := stateProvider(client)

	_, found, err := provider.Lookup(context.Background(), "floci", "000000000000", "infra", "queue_urls", "payment_events.fifo")
	if err != nil {
		t.Fatal(err)
	}
	if found {
		t.Error("lookup should be unavailable when the state bucket is missing")
	}
}

func TestStateLookupConcurrentUseIsSafe(t *testing.T) {
	client := &fakeStateClient{body: stateJSON}
	provider := stateProvider(client)
	ctx := context.Background()

	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			value, found, err := provider.Lookup(ctx, "floci", "000000000000", "infra", "queue_urls", "payment_events.fifo")
			if err != nil || !found || value != "http://localhost:9324/queue" {
				t.Errorf("lookup = %q, %t, %v", value, found, err)
			}
		}()
	}
	wg.Wait()
	if client.calls != 1 {
		t.Errorf("state reads = %d, want 1 (serialized cache fill)", client.calls)
	}
}

func TestStateLookupErrors(t *testing.T) {
	ctx := context.Background()
	t.Run("unknown stack", func(t *testing.T) {
		provider := stateProvider(&fakeStateClient{body: stateJSON})
		_, _, err := provider.Lookup(ctx, "aws", "123456789012", "missing", "queue_urls", "payment_events.fifo")
		if err == nil || !strings.Contains(err.Error(), "is not in the catalog") {
			t.Fatalf("err = %v, want catalog error", err)
		}
	})
	t.Run("client error", func(t *testing.T) {
		want := errors.New("boom")
		provider := stateProvider(&fakeStateClient{err: want})
		_, _, err := provider.Lookup(ctx, "aws", "123456789012", "infra", "queue_urls", "payment_events.fifo")
		if !errors.Is(err, want) {
			t.Fatalf("err = %v, want %v", err, want)
		}
	})
	t.Run("bad state json", func(t *testing.T) {
		provider := stateProvider(&fakeStateClient{body: "not json"})
		_, _, err := provider.Lookup(ctx, "aws", "123456789012", "infra", "queue_urls", "payment_events.fifo")
		if err == nil || !strings.Contains(err.Error(), "decode state for infra") {
			t.Fatalf("err = %v, want decode error", err)
		}
	})
}
