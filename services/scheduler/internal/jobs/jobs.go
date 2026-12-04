// Package jobs defines the scheduled calls the runner executes.
package jobs

import (
	"context"
	"sort"
	"time"

	"github.com/kunalPisolkar24/detectAI/services/scheduler/internal/usersclient"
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

// Registry is the fixed set of jobs both entrypoints draw from.
type Registry struct {
	jobs map[string]Job
}

// NewRegistry registers every job once.
func NewRegistry() *Registry {
	registry := &Registry{jobs: make(map[string]Job)}
	for _, job := range []Job{
		SessionCleanup{},
		PaymentSweep{},
		PaymentEventsCleanup{},
		PaymentBatch{},
	} {
		registry.jobs[job.Name()] = job
	}
	return registry
}

// Lookup returns the job registered under name.
func (r *Registry) Lookup(name string) (Job, bool) {
	job, ok := r.jobs[name]
	return job, ok
}

// Names returns the registered names in stable order.
func (r *Registry) Names() []string {
	names := make([]string, 0, len(r.jobs))
	for name := range r.jobs {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}
