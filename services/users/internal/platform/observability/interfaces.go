// Package observability is the telemetry seam for the users service; no
// OTel import reaches its callers.
package observability

import (
	"context"
	"time"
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
	CacheOperationUserGet           = "user_get"
	CacheOperationUserPointer       = "user_pointer"
	CacheOperationUserNegative      = "user_negative"
	CacheOperationUserPut           = "user_put"
	CacheOperationUserInvalidate    = "user_invalidate"
	CacheOperationSessionGet        = "session_get"
	CacheOperationSessionEpoch      = "session_epoch"
	CacheOperationSessionNegative   = "session_negative"
	CacheOperationSessionPut        = "session_put"
	CacheOperationSessionInvalidate = "session_invalidate"
	CacheOperationGeoGet            = "geo_get"
	CacheOperationGeoPut            = "geo_put"
)

const (
	DownstreamChats         = "chats"
	DownstreamInference     = "inference"
	DownstreamIPGeolocation = "ipgeolocation"
)

const (
	AuthRefusalAPIKey  = "api_key"
	AuthRefusalSession = "session"
)
