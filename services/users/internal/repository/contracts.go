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
	UpdateAuthIdentityEmail(ctx context.Context, id uuid.UUID, email string) error
	DeleteAuthIdentity(ctx context.Context, id uuid.UUID) error
}

type PaymentAddressRepository interface {
	UpsertPaymentAddress(ctx context.Context, address paymentmodels.PaymentAddress) error
	GetPaymentAddress(ctx context.Context, environment, addressID string) (paymentmodels.PaymentAddress, error)
}

type PaymentCustomerRepository interface {
	UpsertPaymentCustomer(ctx context.Context, customer paymentmodels.PaymentCustomer) error
	GetPaymentCustomer(ctx context.Context, environment, customerID string) (paymentmodels.PaymentCustomer, error)
	ListPaymentCustomersForUser(ctx context.Context, userID uuid.UUID) ([]paymentmodels.PaymentCustomer, error)
}

type PaymentEventRepository interface {
	CreatePaymentEvent(ctx context.Context, event paymentmodels.PaymentEvent) (bool, error)
	GetPaymentEvent(ctx context.Context, eventID string) (paymentmodels.PaymentEvent, error)
	ClaimPaymentEvents(ctx context.Context, limit int, lease time.Duration) ([]paymentmodels.PaymentEvent, error)
	MarkPaymentEventApplied(ctx context.Context, eventID string, appliedAt time.Time) error
	MarkPaymentEventFailed(ctx context.Context, eventID, failure string, nextAttemptAt time.Time) error
	SetPaymentEventStatus(ctx context.Context, eventID, status string) error
	ReleasePaymentEvent(ctx context.Context, eventID string) error
	CleanupPaymentEvents(ctx context.Context, olderThan time.Duration, limit int) (int, error)
}

type PaymentSubscriptionRepository interface {
	UpsertPaymentSubscription(ctx context.Context, subscription paymentmodels.PaymentSubscription) error
	GetPaymentSubscription(ctx context.Context, environment, subscriptionID string) (paymentmodels.PaymentSubscription, error)
	ListPaymentSubscriptionsForUser(ctx context.Context, userID uuid.UUID) ([]paymentmodels.PaymentSubscription, error)
	ListDuePaymentSubscriptions(ctx context.Context, environment string, sweepTime time.Time, limit int) ([]paymentmodels.PaymentSubscription, error)
}

type PaymentTransactionRepository interface {
	UpsertPaymentTransaction(ctx context.Context, transaction paymentmodels.PaymentTransaction) error
	GetPaymentTransaction(ctx context.Context, environment, transactionID string) (paymentmodels.PaymentTransaction, error)
	ListPaymentTransactionsForUser(ctx context.Context, userID uuid.UUID, limit int) ([]paymentmodels.PaymentTransaction, error)
}

type SessionRepository interface {
	RegisterUser(ctx context.Context, user authmodels.User, session authmodels.Session, identityID uuid.UUID) error
	RegisterOAuthUser(ctx context.Context, user authmodels.User, session authmodels.Session, identityID uuid.UUID, emailVerifiedAt time.Time, provider authmodels.Provider, providerAccountID string) error
	CreateSession(ctx context.Context, session authmodels.Session) error
	GetSessionByID(ctx context.Context, id uuid.UUID) (authmodels.SessionLookup, error)
	RotateSession(ctx context.Context, id uuid.UUID, newHash []byte, expectedVersion int, newExpiresAt time.Time) error
	TouchSession(ctx context.Context, id uuid.UUID, seenAt time.Time) (bool, error)
	ListSessionsForUser(ctx context.Context, userID uuid.UUID) ([]authmodels.SessionSummary, error)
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
	DeleteUser(ctx context.Context, id uuid.UUID) error
}
