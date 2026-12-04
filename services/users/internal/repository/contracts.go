package repository

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/kunalPisolkar24/detectAI/services/users/internal/models"
)

type AuthIdentityRepository interface {
	CreateAuthIdentity(ctx context.Context, identity models.Identity) error
	GetAuthIdentity(ctx context.Context, provider models.Provider, accountID string) (models.Identity, error)
	ListAuthIdentitiesForUser(ctx context.Context, userID uuid.UUID) ([]models.Identity, error)
	UpdateAuthIdentityEmail(ctx context.Context, id uuid.UUID, email string) error
	DeleteAuthIdentity(ctx context.Context, id uuid.UUID) error
}

type PaymentAddressRepository interface {
	UpsertPaymentAddress(ctx context.Context, address models.PaymentAddress) error
	GetPaymentAddress(ctx context.Context, environment, addressID string) (models.PaymentAddress, error)
}

type PaymentCustomerRepository interface {
	UpsertPaymentCustomer(ctx context.Context, customer models.PaymentCustomer) error
	GetPaymentCustomer(ctx context.Context, environment, customerID string) (models.PaymentCustomer, error)
	ListPaymentCustomersForUser(ctx context.Context, userID uuid.UUID) ([]models.PaymentCustomer, error)
}

type PaymentEventRepository interface {
	CreatePaymentEvent(ctx context.Context, event models.PaymentEvent) (bool, error)
	GetPaymentEvent(ctx context.Context, eventID string) (models.PaymentEvent, error)
	ClaimPaymentEvents(ctx context.Context, limit int, lease time.Duration) ([]models.PaymentEvent, error)
	MarkPaymentEventApplied(ctx context.Context, eventID string, appliedAt time.Time) error
	MarkPaymentEventFailed(ctx context.Context, eventID, failure string, nextAttemptAt time.Time) error
	SetPaymentEventStatus(ctx context.Context, eventID, status string) error
	ReleasePaymentEvent(ctx context.Context, eventID string) error
	CleanupPaymentEvents(ctx context.Context, olderThan time.Duration, limit int) (int, error)
}

type PaymentSubscriptionRepository interface {
	UpsertPaymentSubscription(ctx context.Context, subscription models.PaymentSubscription) error
	GetPaymentSubscription(ctx context.Context, environment, subscriptionID string) (models.PaymentSubscription, error)
	ListPaymentSubscriptionsForUser(ctx context.Context, userID uuid.UUID) ([]models.PaymentSubscription, error)
	ListDuePaymentSubscriptions(ctx context.Context, environment string, sweepTime time.Time, limit int) ([]models.PaymentSubscription, error)
}

type PaymentTransactionRepository interface {
	UpsertPaymentTransaction(ctx context.Context, transaction models.PaymentTransaction) error
	GetPaymentTransaction(ctx context.Context, environment, transactionID string) (models.PaymentTransaction, error)
	ListPaymentTransactionsForUser(ctx context.Context, userID uuid.UUID, limit int) ([]models.PaymentTransaction, error)
}

type SessionRepository interface {
	RegisterUser(ctx context.Context, user models.User, session models.Session, identityID uuid.UUID) error
	RegisterOAuthUser(ctx context.Context, user models.User, session models.Session, identityID uuid.UUID, emailVerifiedAt time.Time, provider models.Provider, providerAccountID string) error
	CreateSession(ctx context.Context, session models.Session) error
	GetSessionByID(ctx context.Context, id uuid.UUID) (models.SessionLookup, error)
	RotateSession(ctx context.Context, id uuid.UUID, newHash []byte, expectedVersion int, newExpiresAt time.Time) error
	TouchSession(ctx context.Context, id uuid.UUID, seenAt time.Time) (bool, error)
	ListSessionsForUser(ctx context.Context, userID uuid.UUID) ([]models.SessionSummary, error)
	RevokeSession(ctx context.Context, id, userID uuid.UUID) error
	RevokeAllSessionsForUser(ctx context.Context, userID uuid.UUID) error
	CleanupExpiredSessions(ctx context.Context, limit int) (int, error)
}

type UsageCounterRepository interface {
	ConsumeUsage(ctx context.Context, userID uuid.UUID, day time.Time, limit int) (models.UsageDecision, error)
	GetUsage(ctx context.Context, userID uuid.UUID, day time.Time, limit int) (models.Usage, error)
}

type UserRepository interface {
	GetUserByID(ctx context.Context, id uuid.UUID) (models.User, error)
	GetUserByEmail(ctx context.Context, email string) (models.User, error)
	GetCredentialsByEmail(ctx context.Context, email string) (models.Credentials, error)
	UpdateUserProfile(ctx context.Context, id uuid.UUID, name, firstName, lastName, image string) error
	SetEmailVerified(ctx context.Context, id uuid.UUID, verifiedAt time.Time) error
	DeleteUser(ctx context.Context, id uuid.UUID) error
}
