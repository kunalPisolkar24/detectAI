// Package queue is the dev-plane SQS transport; Lambda receives deliveries
// through its event source mapping and never polls.
package queue

import (
	"context"
	"time"
)

// Message is one received delivery; no SDK type crosses this seam.
type Message struct {
	ID            string
	ReceiptHandle string
	Body          []byte
	Attributes    map[string]string
}

// Queue is the dev poller's receive/delete surface.
type Queue interface {
	Receive(ctx context.Context, batchSize int, wait time.Duration) ([]Message, error)
	DeleteBatch(ctx context.Context, msgs []Message) error
}
