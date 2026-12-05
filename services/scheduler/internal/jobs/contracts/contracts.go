// Package contracts holds the vocabulary shared by the scheduled jobs and their callers.
package contracts

import (
	"context"
	"time"

	"github.com/kunalPisolkar24/detectAI/services/scheduler/internal/platform/usersclient"
)

const (
	SessionCleanupName       = "session-cleanup"
	PaymentSweepName         = "payment-sweep"
	PaymentEventsCleanupName = "payment-events-cleanup"
	PaymentBatchName         = "payment-events-process"
)

// Result carries the counters returned by the users service; each job fills
// only the fields its endpoint reports.
type Result struct {
	Deleted  int
	Canceled int
	Applied  int
	Stale    int
	Ignored  int
	Retried  int
	Orphaned int
}

// Parameters are the resolved request values shared by the jobs.
type Parameters struct {
	SweepEnvironment          string
	SessionCleanupBatchLimit  int
	PaymentSweepBatchLimit    int
	PaymentEventsCleanupLimit int
	PaymentEventsOlderThan    time.Duration
	PaymentBatchLimit         int
	PaymentBatchLease         time.Duration
}

// Job is one HTTP call against the users service.
type Job interface {
	Name() string
	Run(ctx context.Context, client *usersclient.Client, params Parameters) (Result, error)
}
