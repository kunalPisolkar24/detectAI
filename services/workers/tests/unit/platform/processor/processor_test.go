package processor_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/kunalPisolkar24/detectAI/services/workers/internal/consumers/contracts"
	"github.com/kunalPisolkar24/detectAI/services/workers/internal/platform/processor"
)

type stubConsumer struct {
	failIDs map[string]bool
	seen    []string
}

func (s *stubConsumer) Name() string { return "stub" }
func (s *stubConsumer) Handle(_ context.Context, msg contracts.Message) error {
	s.seen = append(s.seen, msg.ID)
	if s.failIDs[msg.ID] {
		return errors.New("boom")
	}
	return nil
}

func TestProcessContinuesPastFailuresInOrder(t *testing.T) {
	consumer := &stubConsumer{failIDs: map[string]bool{"m2": true}}
	msgs := []contracts.Message{{ID: "m1"}, {ID: "m2"}, {ID: "m3"}}
	failed := processor.Process(context.Background(), consumer, msgs, time.Second)
	if len(failed) != 1 || failed[0] != "m2" {
		t.Fatalf("failed = %v, want [m2]", failed)
	}
	if len(consumer.seen) != 3 || consumer.seen[0] != "m1" || consumer.seen[1] != "m2" || consumer.seen[2] != "m3" {
		t.Fatalf("order = %v, want sequential m1 m2 m3", consumer.seen)
	}
}

func TestProcessAllSucceed(t *testing.T) {
	consumer := &stubConsumer{}
	failed := processor.Process(context.Background(), consumer, []contracts.Message{{ID: "m1"}}, 0)
	if len(failed) != 0 {
		t.Fatalf("failed = %v, want none", failed)
	}
}
