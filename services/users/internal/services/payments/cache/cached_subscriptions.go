// Package cache holds the cached subscription reader used by the payments
// read path and the usage premium gate.
package cache

import (
	"context"
	"log/slog"
	"time"

	"github.com/google/uuid"

	paymentmodels "github.com/kunalPisolkar24/detectAI/services/users/internal/models/payments"
	"github.com/kunalPisolkar24/detectAI/services/users/internal/platform/cache/coalescer"
	"github.com/kunalPisolkar24/detectAI/services/users/internal/platform/cache/keys"
	"github.com/kunalPisolkar24/detectAI/services/users/internal/platform/cache/lock"
	"github.com/kunalPisolkar24/detectAI/services/users/internal/platform/cache/store"
	"github.com/kunalPisolkar24/detectAI/services/users/internal/platform/observability"
)

const envelopeVersion = 1

type envelope struct {
	Version       int                                 `json:"v"`
	Subscriptions []paymentmodels.PaymentSubscription `json:"subscriptions"`
}

type SubscriptionLister interface {
	ListPaymentSubscriptionsForUser(ctx context.Context, userID uuid.UUID) ([]paymentmodels.PaymentSubscription, error)
}

type CachedSubscriptions struct {
	repo         SubscriptionLister
	store        store.Store
	locker       lock.Locker
	policy       lock.Policy
	queryTimeout time.Duration
	flights      coalescer.Coalescer
	telemetry    observability.Telemetry
}

func NewCachedSubscriptions(
	repo SubscriptionLister,
	store store.Store,
	locker lock.Locker,
	policy lock.Policy,
	queryTimeout time.Duration,
	flights coalescer.Coalescer,
	telemetry observability.Telemetry,
) *CachedSubscriptions {
	return &CachedSubscriptions{
		repo:         repo,
		store:        store,
		locker:       locker,
		policy:       policy,
		queryTimeout: queryTimeout,
		flights:      flights,
		telemetry:    telemetry,
	}
}

func (s *CachedSubscriptions) ListPaymentSubscriptionsForUser(ctx context.Context, userID uuid.UUID) ([]paymentmodels.PaymentSubscription, error) {
	resource := keys.SubscriptionResource(userID.String())
	return coalescer.Coalesce(s.flights, ctx, keys.FlightKey("subscription", resource), func(ctx context.Context) ([]paymentmodels.PaymentSubscription, error) {
		return s.read(ctx, keys.DataKey(resource), resource, func(ctx context.Context) ([]paymentmodels.PaymentSubscription, error) {
			return s.repo.ListPaymentSubscriptionsForUser(ctx, userID)
		})
	})
}

func (s *CachedSubscriptions) Invalidate(ctx context.Context, id uuid.UUID) error {
	resource := keys.SubscriptionResource(id.String())
	_, err := lock.Execute(ctx, s.locker, keys.LockKey(resource), s.policy, func(ctx context.Context) (struct{}, error) {
		s.invalidateKey(ctx, keys.DataKey(resource))
		return struct{}{}, nil
	})
	return err
}

func (s *CachedSubscriptions) read(
	ctx context.Context,
	key, resource string,
	fetch func(context.Context) ([]paymentmodels.PaymentSubscription, error),
) ([]paymentmodels.PaymentSubscription, error) {
	if subs, ok := s.cached(ctx, key); ok {
		return subs, nil
	}
	return lock.Execute(ctx, s.locker, keys.LockKey(resource), s.policy, func(ctx context.Context) ([]paymentmodels.PaymentSubscription, error) {
		if subs, ok := s.cached(ctx, key); ok {
			return subs, nil
		}
		subs, err := within(ctx, s.queryTimeout, fetch)
		if err != nil {
			return nil, err
		}
		if subs == nil {
			subs = []paymentmodels.PaymentSubscription{}
		}
		s.put(ctx, key, envelope{Version: envelopeVersion, Subscriptions: subs}, keys.SubscriptionTTL)
		return subs, nil
	})
}

func (s *CachedSubscriptions) cached(ctx context.Context, key string) ([]paymentmodels.PaymentSubscription, bool) {
	start := time.Now()
	var entry envelope
	found, err := s.store.Get(ctx, key, &entry)
	if err != nil {
		s.recordCache(observability.CacheOperationSubscriptionGet, observability.CacheError, start)
		slog.Warn("cache: subscription read failed", "key", key, "error", err)
		return nil, false
	}
	if !found || entry.Version != envelopeVersion {
		s.recordCache(observability.CacheOperationSubscriptionGet, observability.CacheMiss, start)
		return nil, false
	}
	s.recordCache(observability.CacheOperationSubscriptionGet, observability.CacheHit, start)
	return entry.Subscriptions, true
}

func (s *CachedSubscriptions) put(ctx context.Context, key string, value any, ttl time.Duration) {
	start := time.Now()
	if err := s.store.Set(ctx, key, value, ttl); err != nil {
		s.recordCache(observability.CacheOperationSubscriptionPut, observability.CacheError, start)
		slog.Warn("cache: subscription write failed", "key", key, "error", err)
		return
	}
	s.recordCache(observability.CacheOperationSubscriptionPut, observability.CacheOK, start)
}

func (s *CachedSubscriptions) invalidateKey(ctx context.Context, keysToDelete ...string) {
	start := time.Now()
	if err := s.store.Delete(ctx, keysToDelete...); err != nil {
		s.recordCache(observability.CacheOperationSubscriptionInvalidate, observability.CacheError, start)
		slog.Warn("cache: subscription invalidation failed", "keys", keysToDelete, "error", err)
		return
	}
	s.recordCache(observability.CacheOperationSubscriptionInvalidate, observability.CacheOK, start)
}

func (s *CachedSubscriptions) recordCache(operation string, result observability.CacheResult, start time.Time) {
	if s.telemetry != nil {
		s.telemetry.RecordCacheOp(operation, result, time.Since(start))
	}
}

func within[T any](ctx context.Context, timeout time.Duration, fn func(context.Context) (T, error)) (T, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	return fn(ctx)
}
