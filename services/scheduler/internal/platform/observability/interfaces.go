// Package observability instruments scheduled job execution.
package observability

import (
	"context"
	"time"
)

// Telemetry is the app-facing seam; no OTel import reaches it.
type Telemetry interface {
	TrackJob(ctx context.Context, job string) (context.Context, func())

	RecordJob(job, status string, duration time.Duration)

	RecordFailure(job, reason string)

	// Flush pushes pending telemetry after a Lambda invocation, where the
	// process stays warm and no Shutdown follows.
	Flush(ctx context.Context) error

	// Shutdown drains spans, metrics, and logs; export leftovers never fail the process.
	Shutdown(ctx context.Context) error
}

const (
	JobSuccess = "success"
	JobError   = "error"
)
