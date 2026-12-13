// Package observability is the telemetry seam for the users service; no
// OTel import reaches its callers.
package observability

import (
	"context"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

// Telemetry is the app-facing seam; no OTel import reaches it.
type Telemetry interface {
	TrackRPC(ctx context.Context, procedure string) (context.Context, func(RPCStatus))

	RecordRPC(procedure string, code RPCStatus, duration time.Duration)

	RecordCacheOp(operation string, result CacheResult, duration time.Duration)

	RecordDatastoreOp(operation string, result DatastoreResult, duration time.Duration)

	RecordRateLimitRefusal(scope string)

	RecordAuthRefusal(reason string)

	RecordDownstream(service, procedure, code string, duration time.Duration)

	RecordUsageRefusal()

	RecordUsageCharge(premium bool)

	RecordPaymentEventOutcome(outcome string)

	Shutdown(ctx context.Context) error
}

type RPCStatus string

const (
	RPCStatusOK       RPCStatus = "ok"
	RPCStatusInternal RPCStatus = "internal"
)

type CacheResult string

const (
	CacheHit   CacheResult = "hit"
	CacheMiss  CacheResult = "miss"
	CacheOK    CacheResult = "ok"
	CacheError CacheResult = "error"
)

type DatastoreResult string

const (
	DatastoreOK          DatastoreResult = "ok"
	DatastoreNotFound    DatastoreResult = "not_found"
	DatastoreConflict    DatastoreResult = "conflict"
	DatastoreUnavailable DatastoreResult = "unavailable"
	DatastoreError       DatastoreResult = "error"
)

const (
	CacheOperationUserGet                = "user_get"
	CacheOperationUserPointer            = "user_pointer"
	CacheOperationUserNegative           = "user_negative"
	CacheOperationUserPut                = "user_put"
	CacheOperationUserInvalidate         = "user_invalidate"
	CacheOperationSessionGet             = "session_get"
	CacheOperationSessionEpoch           = "session_epoch"
	CacheOperationSessionNegative        = "session_negative"
	CacheOperationSessionPut             = "session_put"
	CacheOperationSessionInvalidate      = "session_invalidate"
	CacheOperationGeoGet                 = "geo_get"
	CacheOperationGeoPut                 = "geo_put"
	CacheOperationSubscriptionGet        = "subscription_get"
	CacheOperationSubscriptionPut        = "subscription_put"
	CacheOperationSubscriptionInvalidate = "subscription_invalidate"
)

const (
	DownstreamChats         = "chats"
	DownstreamInference     = "inference"
	DownstreamIPGeolocation = "ipgeolocation"
	DownstreamPaddle        = "paddle"
)

const (
	AuthRefusalAPIKey  = "api_key"
	AuthRefusalSession = "session"
)

// Wire attaches the HTTP-level instrumentation (route spans) to the engine
// when the telemetry implementation provides it.
func Wire(t Telemetry, engine *gin.Engine) {
	if instrumenter, ok := t.(engineInstrumenter); ok {
		instrumenter.InstrumentEngine(engine)
	}
}

type engineInstrumenter interface {
	InstrumentEngine(*gin.Engine)
}

func methodOf(procedure string) string {
	if index := strings.LastIndex(procedure, "/"); index >= 0 {
		return procedure[index+1:]
	}
	return procedure
}
