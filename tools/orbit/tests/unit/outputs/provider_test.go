package outputs_test

import (
	"context"
	"errors"
	"testing"

	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/outputs"
)

func TestChainStopsAtFirstFound(t *testing.T) {
	first := &fakeProvider{found: true, value: "first"}
	second := &fakeProvider{found: true, value: "second"}
	provider := outputs.Chain{first, second}

	value, found, err := provider.Lookup(context.Background(), "dev", "123456789012", "infra", "queue_urls", "payment_events.fifo")
	if err != nil {
		t.Fatal(err)
	}
	if !found || value != "first" {
		t.Fatalf("lookup = %q, %t", value, found)
	}
	assertCalls(t, first.calls, []string{"dev/123456789012/infra/queue_urls/payment_events.fifo"})
	if len(second.calls) != 0 {
		t.Errorf("second provider was called: %v", second.calls)
	}
}

func TestChainFallsThroughWhenNotFound(t *testing.T) {
	first := &fakeProvider{}
	second := &fakeProvider{found: true, value: "second"}
	provider := outputs.Chain{first, second}

	value, found, err := provider.Lookup(context.Background(), "dev", "123456789012", "infra", "queue_urls", "payment_events.fifo")
	if err != nil {
		t.Fatal(err)
	}
	if !found || value != "second" {
		t.Fatalf("lookup = %q, %t", value, found)
	}
	assertCalls(t, second.calls, []string{"dev/123456789012/infra/queue_urls/payment_events.fifo"})
}

func TestChainPropagatesError(t *testing.T) {
	want := errors.New("boom")
	provider := outputs.Chain{&fakeProvider{err: want}, &fakeProvider{found: true, value: "second"}}

	_, _, err := provider.Lookup(context.Background(), "dev", "123456789012", "infra", "queue_urls", "payment_events.fifo")
	if !errors.Is(err, want) {
		t.Fatalf("err = %v, want %v", err, want)
	}
}

func TestChainExhausted(t *testing.T) {
	provider := outputs.Chain{&fakeProvider{}, &fakeProvider{}}

	_, found, err := provider.Lookup(context.Background(), "dev", "123456789012", "infra", "queue_urls", "payment_events.fifo")
	if err != nil {
		t.Fatal(err)
	}
	if found {
		t.Error("lookup should not be found")
	}
}
