package geo

import (
	"context"
	"log/slog"
	"net/netip"
	"time"

	"github.com/kunalPisolkar24/detectAI/services/users/internal/platform/cache/keys"
	"github.com/kunalPisolkar24/detectAI/services/users/internal/platform/cache/store"
)

type Cached struct {
	locator Locator
	store   store.Store
	ttl     time.Duration
}

func NewCached(locator Locator, cache store.Store, ttl time.Duration) *Cached {
	return &Cached{locator: locator, store: cache, ttl: ttl}
}

func (c *Cached) Locate(ctx context.Context, ip netip.Addr) (Location, error) {
	if !Public(ip) {
		return Location{}, nil
	}
	key := keys.DataKey(keys.GeoIPResource(ip.String()))

	var location Location
	found, err := c.store.Get(ctx, key, &location)
	if err != nil {
		slog.WarnContext(ctx, "geo: cache read failed", "error", err)
	} else if found {
		return location, nil
	}

	location, err = c.locator.Locate(ctx, ip)
	if err != nil {
		return Location{}, err
	}
	if err := c.store.Set(ctx, key, location, c.ttl); err != nil {
		slog.WarnContext(ctx, "geo: cache write failed", "error", err)
	}
	return location, nil
}
