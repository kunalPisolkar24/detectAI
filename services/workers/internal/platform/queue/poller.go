package queue

import (
	"context"
	"log/slog"
	"time"

	"github.com/kunalPisolkar24/detectAI/services/workers/internal/consumers/contracts"
	"github.com/kunalPisolkar24/detectAI/services/workers/internal/platform/observability"
	"github.com/kunalPisolkar24/detectAI/services/workers/internal/platform/processor"
)

// Poller long-polls one queue until its context is cancelled. Failed
// messages are left untouched: they reappear after the visibility timeout
// and redrive to the DLQ after the queue's receive budget is spent.
type Poller struct {
	queue         Queue
	consumer      contracts.Consumer
	batchSize     int
	wait          time.Duration
	backoff       time.Duration
	ingestTimeout time.Duration
	obs           observability.Telemetry
}

func NewPoller(queue Queue, consumer contracts.Consumer, batchSize int, wait, backoff, ingestTimeout time.Duration, obs observability.Telemetry) *Poller {
	return &Poller{
		queue: queue, consumer: consumer, batchSize: batchSize,
		wait: wait, backoff: backoff, ingestTimeout: ingestTimeout, obs: obs,
	}
}

func (p *Poller) Run(ctx context.Context) {
	for ctx.Err() == nil {
		msgs, err := p.queue.Receive(ctx, p.batchSize, p.wait)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			slog.Warn("queue: receive failed", "consumer", p.consumer.Name(), "error", err)
			if sleepErr := sleep(ctx, p.backoff); sleepErr != nil {
				return
			}
			continue
		}
		if len(msgs) == 0 {
			continue
		}
		p.process(ctx, msgs)
	}
}

func (p *Poller) process(ctx context.Context, msgs []Message) {
	started := time.Now()
	trackCtx, end := p.obs.TrackJob(ctx, p.consumer.Name())
	failed := processor.Process(trackCtx, p.consumer, contractsOf(msgs), p.ingestTimeout)
	elapsed := time.Since(started)

	status := observability.JobSuccess
	if len(failed) > 0 {
		status = observability.JobError
		p.obs.RecordFailure(p.consumer.Name(), "message_failed")
	}
	p.obs.RecordJob(p.consumer.Name(), status, elapsed)
	slog.InfoContext(trackCtx, "batch completed", "consumer", p.consumer.Name(), "status", status,
		"messages", len(msgs), "succeeded", len(msgs)-len(failed), "failed", len(failed), "duration_ms", elapsed.Milliseconds())
	end()

	failedSet := make(map[string]bool, len(failed))
	for _, id := range failed {
		failedSet[id] = true
	}
	var succeeded []Message
	for _, msg := range msgs {
		if !failedSet[msg.ID] {
			succeeded = append(succeeded, msg)
		}
	}
	if len(succeeded) == 0 {
		return
	}
	if err := p.queue.DeleteBatch(ctx, succeeded); err != nil {
		slog.Warn("queue: delete batch failed; messages will redeliver", "consumer", p.consumer.Name(), "error", err)
	}
}

func contractsOf(msgs []Message) []contracts.Message {
	out := make([]contracts.Message, 0, len(msgs))
	for _, msg := range msgs {
		out = append(out, contracts.Message{
			ID: msg.ID, Body: msg.Body, Attributes: msg.Attributes,
		})
	}
	return out
}

func sleep(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return nil
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}
