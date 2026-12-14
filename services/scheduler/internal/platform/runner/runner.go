// Package runner executes one named job behind a shared timeout and telemetry path.
package runner

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/kunalPisolkar24/detectAI/services/scheduler/internal/jobs"
	"github.com/kunalPisolkar24/detectAI/services/scheduler/internal/platform/observability"
	"github.com/kunalPisolkar24/detectAI/services/scheduler/internal/platform/usersclient"
)

// Runner is the single execution seam shared by the dev scheduler and the Lambda.
type Runner struct {
	client       *usersclient.Client
	registry     *jobs.Registry
	params       jobs.Parameters
	obs          observability.Telemetry
	jobTimeout   time.Duration
	batchTimeout time.Duration
}

// New wires the runner from the boot dependencies.
func New(client *usersclient.Client, registry *jobs.Registry, params jobs.Parameters, obs observability.Telemetry, jobTimeout, batchTimeout time.Duration) *Runner {
	return &Runner{
		client:       client,
		registry:     registry,
		params:       params,
		obs:          obs,
		jobTimeout:   jobTimeout,
		batchTimeout: batchTimeout,
	}
}

// Names exposes the registered jobs for scheduler setup.
func (r *Runner) Names() []string { return r.registry.Names() }

// Timeout is the configured budget for one job.
func (r *Runner) Timeout(name string) time.Duration {
	if name == jobs.PaymentBatchName {
		return r.batchTimeout
	}
	return r.jobTimeout
}

// Run executes one job with its configured timeout and records its outcome.
func (r *Runner) Run(ctx context.Context, name string) (jobs.Result, error) {
	job, ok := r.registry.Lookup(name)
	if !ok {
		return jobs.Result{}, fmt.Errorf("runner: unknown job %q", name)
	}
	ctx, cancel := context.WithTimeout(ctx, r.Timeout(name))
	defer cancel()

	ctx, end := r.obs.TrackJob(ctx, name)
	defer end()

	started := time.Now()
	result, err := job.Run(ctx, r.client, r.params)
	elapsed := time.Since(started)
	status := observability.JobSuccess
	if err != nil {
		status = observability.JobError
		r.obs.RecordFailure(name, "api_call")
		slog.ErrorContext(ctx, "job failed", "job", name, "status", status, "duration_ms", elapsed.Milliseconds(), "error", err)
	} else {
		slog.InfoContext(ctx, "job completed", "job", name, "status", status, "duration_ms", elapsed.Milliseconds(),
			"deleted", result.Deleted, "canceled", result.Canceled, "applied", result.Applied,
			"stale", result.Stale, "ignored", result.Ignored, "retried", result.Retried, "orphaned", result.Orphaned)
	}
	r.obs.RecordJob(name, status, elapsed)
	if err != nil {
		return jobs.Result{}, fmt.Errorf("runner: %s: %w", name, err)
	}
	return result, nil
}
