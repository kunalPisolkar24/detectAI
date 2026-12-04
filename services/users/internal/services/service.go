package services

import (
	"time"

	"github.com/kunalPisolkar24/detectAI/services/users/internal/auth/password"
	"github.com/kunalPisolkar24/detectAI/services/users/internal/auth/token"
	"github.com/kunalPisolkar24/detectAI/services/users/internal/cache/coalescer"
	"github.com/kunalPisolkar24/detectAI/services/users/internal/cache/lock"
	"github.com/kunalPisolkar24/detectAI/services/users/internal/cache/store"
	"github.com/kunalPisolkar24/detectAI/services/users/internal/client/geo"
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

func NewAuthService(
	users repository.UserRepository,
	sessions repository.SessionRepository,
	hasher password.Hasher,
	access token.AccessIssuer,
	refreshTokens *token.RefreshTokens,
	accessTTL time.Duration,
	locker lock.Locker,
	lockPolicy lock.Policy,
	locator geo.Locator,
) *AuthService {
	if locator == nil {
		locator = geo.Null{}
	}
	return &AuthService{
		users:         users,
		sessions:      sessions,
		hasher:        hasher,
		access:        access,
		refreshTokens: refreshTokens,
		accessTTL:     accessTTL,
		locker:        locker,
		lockPolicy:    lockPolicy,
		locator:       locator,
	}
}

func NewUserService(
	users repository.UserRepository,
	sessions repository.SessionRepository,
	cache UserCacheInvalidator,
) *UserService {
	return &UserService{
		users:    users,
		sessions: sessions,
		cache:    cache,
	}
}

func NewPaymentService(
	tx repository.Transactor,
	events repository.PaymentEventRepository,
	subscriptions repository.PaymentSubscriptionRepository,
	cache UserCacheInvalidator,
) *PaymentService {
	return &PaymentService{
		tx:            tx,
		events:        events,
		subscriptions: subscriptions,
		cache:         cache,
	}
}
