package repository

import (
	"context"
	"time"

	"github.com/google/uuid"

	authmodels "github.com/kunalPisolkar24/detectAI/services/users/internal/models/auth"
	paymentmodels "github.com/kunalPisolkar24/detectAI/services/users/internal/models/payments"
	usagemodels "github.com/kunalPisolkar24/detectAI/services/users/internal/models/usage"
)

type AuthIdentityRepository interface {
	CreateAuthIdentity(ctx context.Context, identity authmodels.Identity) error
	GetAuthIdentity(ctx context.Context, provider authmodels.Provider, accountID string) (authmodels.Identity, error)
	ListAuthIdentitiesForUser(ctx context.Context, userID uuid.UUID) ([]authmodels.Identity, error)
}

type PaymentAddressRepository interface {
	UpsertPaymentAddress(ctx context.Context, address paymentmodels.PaymentAddress) error
	GetPaymentAddress(ctx context.Context, environment, addressID string) (paymentmodels.PaymentAddress, error)
}

type PaymentCustomerRepository interface {
	UpsertPaymentCustomer(ctx context.Context, customer paymentmodels.PaymentCustomer) error
	GetPaymentCustomer(ctx context.Context, environment, customerID string) (paymentmodels.PaymentCustomer, error)
}

type PaymentMethodRepository interface {
	UpsertPaymentMethod(ctx context.Context, method paymentmodels.PaymentMethod) error
	GetPaymentMethod(ctx context.Context, environment, paymentMethodID string) (paymentmodels.PaymentMethod, error)
	ListPaymentMethodsForUser(ctx context.Context, userID uuid.UUID, environment string) ([]paymentmodels.PaymentMethod, error)
}

type PaymentEventRepository interface {
	CreatePaymentEvent(ctx context.Context, event paymentmodels.PaymentEvent) (bool, error)
	GetPaymentEvent(ctx context.Context, eventID string) (paymentmodels.PaymentEvent, error)
	ClaimPaymentEvents(ctx context.Context, limit int, lease time.Duration) ([]paymentmodels.PaymentEvent, error)
	MarkPaymentEventApplied(ctx context.Context, eventID string, appliedAt time.Time) error
	MarkPaymentEventFailed(ctx context.Context, eventID, failure string, nextAttemptAt time.Time) error
	SetPaymentEventStatus(ctx context.Context, eventID, status, reason string) error
	ReleasePaymentEvent(ctx context.Context, eventID string) error
	CleanupPaymentEvents(ctx context.Context, olderThan time.Duration, limit int) (int, error)
}

type PaymentSubscriptionRepository interface {
	UpsertPaymentSubscription(ctx context.Context, subscription paymentmodels.PaymentSubscription) error
	GetPaymentSubscription(ctx context.Context, environment, subscriptionID string) (paymentmodels.PaymentSubscription, error)
	ListPaymentSubscriptionsForUser(ctx context.Context, userID uuid.UUID) ([]paymentmodels.PaymentSubscription, error)
	ListDuePaymentSubscriptions(ctx context.Context, environment string, sweepTime time.Time, limit int) ([]paymentmodels.PaymentSubscription, error)
	SweepCancelPaymentSubscription(ctx context.Context, environment, subscriptionID string, sweepTime time.Time) (bool, error)
}

type PaymentTransactionRepository interface {
	UpsertPaymentTransaction(ctx context.Context, transaction paymentmodels.PaymentTransaction) error
	GetPaymentTransaction(ctx context.Context, environment, transactionID string) (paymentmodels.PaymentTransaction, error)
	ListPaymentTransactionsForUser(ctx context.Context, userID uuid.UUID, filter paymentmodels.TransactionFilter) ([]paymentmodels.PaymentTransaction, int64, error)
}

type SessionRepository interface {
	RegisterUser(ctx context.Context, user authmodels.User, session authmodels.Session, identityID uuid.UUID) error
	RegisterOAuthUser(ctx context.Context, user authmodels.User, session authmodels.Session, identityID uuid.UUID, emailVerifiedAt time.Time, provider authmodels.Provider, providerAccountID string) error
	CreateSession(ctx context.Context, session authmodels.Session) error
	GetSessionByID(ctx context.Context, id uuid.UUID) (authmodels.SessionLookup, error)
	TouchSession(ctx context.Context, id uuid.UUID, seenAt, expiresAt time.Time, maxAge time.Duration) (bool, error)
	ListSessionsForUser(ctx context.Context, userID, currentID uuid.UUID) ([]authmodels.SessionSummary, error)
	RevokeSession(ctx context.Context, id, userID uuid.UUID) error
	RevokeAllSessionsForUser(ctx context.Context, userID uuid.UUID) error
	CleanupExpiredSessions(ctx context.Context, limit int) (int, error)
}

type UsageCounterRepository interface {
	ConsumeUsage(ctx context.Context, userID uuid.UUID, day time.Time, limit int) (usagemodels.UsageDecision, error)
	GetUsage(ctx context.Context, userID uuid.UUID, day time.Time, limit int) (usagemodels.Usage, error)
}

type UserRepository interface {
	GetUserByID(ctx context.Context, id uuid.UUID) (authmodels.User, error)
	GetUserByEmail(ctx context.Context, email string) (authmodels.User, error)
	GetCredentialsByEmail(ctx context.Context, email string) (authmodels.Credentials, error)
	UpdateUserProfile(ctx context.Context, id uuid.UUID, name, firstName, lastName, image string) error
	SetEmailVerified(ctx context.Context, id uuid.UUID, verifiedAt time.Time) error
}
