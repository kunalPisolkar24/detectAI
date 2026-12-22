package queue

import "errors"

// Retryable publish outcomes; both map to a 503 with Retry-After.
var (
	ErrEnqueueUnavailable = errors.New("queue: enqueue unavailable")
	ErrDeadlineExceeded   = errors.New("queue: publish budget exceeded")
)
