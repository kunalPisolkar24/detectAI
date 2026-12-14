package runner

import (
	"time"

	"github.com/kunalPisolkar24/detectAI/services/scheduler/internal/jobs"
	"github.com/kunalPisolkar24/detectAI/services/scheduler/internal/platform/observability"
)

type Dependencies struct {
	Client       jobs.Poster
	Registry     *jobs.Registry
	Params       jobs.Parameters
	Telemetry    observability.Telemetry
	JobTimeout   time.Duration
	BatchTimeout time.Duration
}
