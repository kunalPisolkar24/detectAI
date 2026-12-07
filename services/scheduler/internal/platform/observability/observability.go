// Package observability instruments scheduled job execution.
package observability

import (
	"context"
	"time"

	"github.com/gin-gonic/gin"
)

// Telemetry is the app-facing seam; no OTel import reaches it.
type Telemetry interface {
	TrackJob(ctx context.Context, job string) (context.Context, func())

	RecordJob(job, status string, duration time.Duration)

	RecordFailure(job, reason string)

	RecordDownstream(procedure, code string, duration time.Duration)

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

// Wire installs the route-span middleware on a wired boot; the null boot installs nothing.
func Wire(t Telemetry, engine *gin.Engine) {
	if instrumenter, ok := t.(engineInstrumenter); ok {
		instrumenter.InstrumentEngine(engine)
	}
}

// engineInstrumenter is what the wired build carries so Wire can type-switch.
type engineInstrumenter interface {
	InstrumentEngine(*gin.Engine)
}
