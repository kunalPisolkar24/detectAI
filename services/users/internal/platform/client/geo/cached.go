package geo

import (
	"context"
	"log/slog"
	"net/netip"
	"time"

	"github.com/kunalPisolkar24/detectAI/services/users/internal/platform/cache/keys"
	"github.com/kunalPisolkar24/detectAI/services/users/internal/platform/cache/store"
	"github.com/kunalPisolkar24/detectAI/services/users/internal/platform/observability"
)

type Cached struct {
	locator   Locator
	store     store.Store
	ttl       time.Duration
	telemetry observability.Telemetry
}

func NewCached(locator Locator, cache store.Store, ttl time.Duration, telemetry observability.Telemetry) *Cached {
	return &Cached{locator: locator, store: cache, ttl: ttl, telemetry: telemetry}
}

func (c *Cached) recordCache(operation string, result observability.CacheResult, start time.Time) {
	if c.telemetry != nil {
		c.telemetry.RecordCacheOp(operation, result, time.Since(start))
	}
}

func (c *Cached) Locate(ctx context.Context, ip netip.Addr) (Location, error) {
	if !Public(ip) {
		return Location{}, nil
	}
	key := keys.DataKey(keys.GeoIPResource(ip.String()))

	var location Location
	getStart := time.Now()
	found, err := c.store.Get(ctx, key, &location)
	switch {
	case err != nil:
		c.recordCache(observability.CacheOperationGeoGet, observability.CacheError, getStart)
		slog.WarnContext(ctx, "geo: cache read failed", "error", err)
	case found:
		c.recordCache(observability.CacheOperationGeoGet, observability.CacheHit, getStart)
		return location, nil
	default:
		c.recordCache(observability.CacheOperationGeoGet, observability.CacheMiss, getStart)
	}

	location, err = c.locator.Locate(ctx, ip)
	if err != nil {
		return Location{}, err
	}
	setStart := time.Now()
	if err := c.store.Set(ctx, key, location, c.ttl); err != nil {
		c.recordCache(observability.CacheOperationGeoPut, observability.CacheError, setStart)
		slog.WarnContext(ctx, "geo: cache write failed", "error", err)
	} else {
		c.recordCache(observability.CacheOperationGeoPut, observability.CacheOK, setStart)
	}
	return location, nil
}
