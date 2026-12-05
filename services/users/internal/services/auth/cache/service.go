package cache

import (
	"time"

	"github.com/kunalPisolkar24/detectAI/services/users/internal/platform/cache/coalescer"
	"github.com/kunalPisolkar24/detectAI/services/users/internal/platform/cache/lock"
	"github.com/kunalPisolkar24/detectAI/services/users/internal/platform/cache/store"
	"github.com/kunalPisolkar24/detectAI/services/users/internal/repository"
)

func NewCachedUsers(
	repo repository.UserRepository,
	store store.Store,
	locker lock.Locker,
	policy lock.Policy,
	queryTimeout time.Duration,
	flights coalescer.Coalescer,
) *CachedUsers {
	return &CachedUsers{
		repo:         repo,
		store:        store,
		locker:       locker,
		policy:       policy,
		queryTimeout: queryTimeout,
		flights:      flights,
	}
}

func NewCachedSessions(
	repo repository.SessionRepository,
	store store.Store,
	locker lock.Locker,
	policy lock.Policy,
	queryTimeout time.Duration,
	flights coalescer.Coalescer,
) *CachedSessions {
	return &CachedSessions{
		repo:         repo,
		store:        store,
		locker:       locker,
		policy:       policy,
		queryTimeout: queryTimeout,
		flights:      flights,
	}
}
