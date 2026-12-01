package outputs_test

import (
	"context"
	"errors"
	"testing"

	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/outputs"
)

func TestStaticLookup(t *testing.T) {
	provider := outputs.Static{Manifest: testCatalog()}

	value, found, err := provider.Lookup(context.Background(), "dev", "infra", "queue_urls", "payment_events.fifo")
	if err != nil {
		t.Fatal(err)
	}
	if !found || value != "http://localhost:9324/queue" {
		t.Errorf("lookup = %q, %t", value, found)
	}

	for _, tc := range []struct {
		name   string
		plane  string
		output string
		item   string
	}{
		{"unknown plane", "aws", "queue_urls", "payment_events.fifo"},
		{"unknown output", "dev", "cache_endpoint_urls", "payment_events.fifo"},
		{"unknown item", "dev", "queue_urls", "missing"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, found, err := provider.Lookup(context.Background(), tc.plane, "infra", tc.output, tc.item)
			if err != nil {
				t.Fatal(err)
			}
			if found {
				t.Error("lookup should not be found")
			}
		})
	}
}

func TestChainStopsAtFirstFound(t *testing.T) {
	first := &fakeProvider{found: true, value: "first"}
	second := &fakeProvider{found: true, value: "second"}
	provider := outputs.Chain{first, second}

	value, found, err := provider.Lookup(context.Background(), "dev", "infra", "queue_urls", "payment_events.fifo")
	if err != nil {
		t.Fatal(err)
	}
	if !found || value != "first" {
		t.Fatalf("lookup = %q, %t", value, found)
	}
	assertCalls(t, first.calls, []string{"dev/infra/queue_urls/payment_events.fifo"})
	if len(second.calls) != 0 {
		t.Errorf("second provider was called: %v", second.calls)
	}
}

func TestChainFallsThroughWhenNotFound(t *testing.T) {
	first := &fakeProvider{}
	second := &fakeProvider{found: true, value: "second"}
	provider := outputs.Chain{first, second}

	value, found, err := provider.Lookup(context.Background(), "dev", "infra", "queue_urls", "payment_events.fifo")
	if err != nil {
		t.Fatal(err)
	}
	if !found || value != "second" {
		t.Fatalf("lookup = %q, %t", value, found)
	}
	assertCalls(t, second.calls, []string{"dev/infra/queue_urls/payment_events.fifo"})
}

func TestChainPropagatesError(t *testing.T) {
	want := errors.New("boom")
	provider := outputs.Chain{&fakeProvider{err: want}, &fakeProvider{found: true, value: "second"}}

	_, _, err := provider.Lookup(context.Background(), "dev", "infra", "queue_urls", "payment_events.fifo")
	if !errors.Is(err, want) {
		t.Fatalf("err = %v, want %v", err, want)
	}
}

func TestChainExhausted(t *testing.T) {
	provider := outputs.Chain{&fakeProvider{}, &fakeProvider{}}

	_, found, err := provider.Lookup(context.Background(), "dev", "infra", "queue_urls", "payment_events.fifo")
	if err != nil {
		t.Fatal(err)
	}
	if found {
		t.Error("lookup should not be found")
	}
}
