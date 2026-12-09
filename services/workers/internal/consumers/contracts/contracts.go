// Package contracts holds the vocabulary every queue consumer shares.
package contracts

import "context"

// Message is one normalized queue delivery; transport types never cross into consumers.
type Message struct {
	ID         string
	SourceARN  string
	Body       []byte
	Attributes map[string]string
}

// Consumer handles one queue's messages by calling its own downstream service.
type Consumer interface {
	Name() string
	Handle(ctx context.Context, msg Message) error
}
