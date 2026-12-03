package repository

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/kunalPisolkar24/detectAI/services/users/internal/db/sqlc"
	"github.com/kunalPisolkar24/detectAI/services/users/internal/models"
)

type PaymentSubscriptionRepository interface {
	UpsertPaymentSubscription(ctx context.Context, subscription models.PaymentSubscription) error
	GetPaymentSubscription(ctx context.Context, environment, subscriptionID string) (models.PaymentSubscription, error)
	ListPaymentSubscriptionsForUser(ctx context.Context, userID uuid.UUID) ([]models.PaymentSubscription, error)
	ListDuePaymentSubscriptions(ctx context.Context, environment string, sweepTime time.Time, limit int) ([]models.PaymentSubscription, error)
}

func (r *Postgres) UpsertPaymentSubscription(ctx context.Context, subscription models.PaymentSubscription) error {
	err := r.queries.UpsertPaymentSubscription(ctx, sqlc.UpsertPaymentSubscriptionParams{
		Environment:          subscription.Environment,
		SubscriptionID:       subscription.SubscriptionID,
		UserID:               subscription.UserID,
		CustomerID:           text(subscription.CustomerID),
		AddressID:            text(subscription.AddressID),
		TransactionID:        text(subscription.TransactionID),
		Status:               subscription.Status,
		PriceID:              text(subscription.PriceID),
		ScheduledAction:      text(subscription.ScheduledAction),
		ScheduledEffectiveAt: nullableTimestamp(subscription.ScheduledEffectiveAt),
		CancelRequestedAt:    nullableTimestamp(subscription.CancelRequestedAt),
		CurrentPeriodStart:   nullableTimestamp(subscription.CurrentPeriodStart),
		CurrentPeriodEnd:     nullableTimestamp(subscription.CurrentPeriodEnd),
		NextBilledAt:         nullableTimestamp(subscription.NextBilledAt),
		CanceledAt:           nullableTimestamp(subscription.CanceledAt),
		LastEventID:          subscription.LastEventID,
		LastOccurredAt:       timestamp(subscription.LastOccurredAt),
	})
	return wrap("upsert payment subscription", err, models.ErrNotFound, nil)
}

func (r *Postgres) GetPaymentSubscription(ctx context.Context, environment, subscriptionID string) (models.PaymentSubscription, error) {
	row, err := r.queries.GetPaymentSubscription(ctx, sqlc.GetPaymentSubscriptionParams{
		Environment:    environment,
		SubscriptionID: subscriptionID,
	})
	if err != nil {
		return models.PaymentSubscription{}, wrap("get payment subscription", err, models.ErrNotFound, nil)
	}
	return paymentSubscriptionFrom(
		row.Environment, row.SubscriptionID, row.UserID,
		row.CustomerID, row.AddressID, row.TransactionID, row.Status,
		row.PriceID, row.ScheduledAction,
		row.ScheduledEffectiveAt, row.CancelRequestedAt, row.CurrentPeriodStart,
		row.CurrentPeriodEnd, row.NextBilledAt, row.CanceledAt,
		row.LastEventID, row.LastOccurredAt, row.CreatedAt, row.UpdatedAt,
	), nil
}

func (r *Postgres) ListPaymentSubscriptionsForUser(ctx context.Context, userID uuid.UUID) ([]models.PaymentSubscription, error) {
	rows, err := r.queries.ListPaymentSubscriptionsForUser(ctx, userID)
	if err != nil {
		return nil, wrap("list payment subscriptions for user", err, nil, nil)
	}
	subscriptions := make([]models.PaymentSubscription, 0, len(rows))
	for _, row := range rows {
		subscriptions = append(subscriptions, paymentSubscriptionFrom(
			row.Environment, row.SubscriptionID, row.UserID,
			row.CustomerID, row.AddressID, row.TransactionID, row.Status,
			row.PriceID, row.ScheduledAction,
			row.ScheduledEffectiveAt, row.CancelRequestedAt, row.CurrentPeriodStart,
			row.CurrentPeriodEnd, row.NextBilledAt, row.CanceledAt,
			row.LastEventID, row.LastOccurredAt, row.CreatedAt, row.UpdatedAt,
		))
	}
	return subscriptions, nil
}

func (r *Postgres) ListDuePaymentSubscriptions(ctx context.Context, environment string, sweepTime time.Time, limit int) ([]models.PaymentSubscription, error) {
	rows, err := r.queries.ListDuePaymentSubscriptions(ctx, sqlc.ListDuePaymentSubscriptionsParams{
		Environment: environment,
		SweepTime:   timestamp(sweepTime),
		BatchLimit:  int32(limit),
	})
	if err != nil {
		return nil, wrap("list due payment subscriptions", err, nil, nil)
	}
	subscriptions := make([]models.PaymentSubscription, 0, len(rows))
	for _, row := range rows {
		subscriptions = append(subscriptions, paymentSubscriptionFrom(
			row.Environment, row.SubscriptionID, row.UserID,
			row.CustomerID, row.AddressID, row.TransactionID, row.Status,
			row.PriceID, row.ScheduledAction,
			row.ScheduledEffectiveAt, row.CancelRequestedAt, row.CurrentPeriodStart,
			row.CurrentPeriodEnd, row.NextBilledAt, row.CanceledAt,
			row.LastEventID, row.LastOccurredAt, row.CreatedAt, row.UpdatedAt,
		))
	}
	return subscriptions, nil
}

func paymentSubscriptionFrom(
	environment, subscriptionID string,
	userID uuid.UUID,
	customerID, addressID, transactionID, status, priceID, scheduledAction string,
	scheduledEffectiveAt, cancelRequestedAt, currentPeriodStart, currentPeriodEnd,
	nextBilledAt, canceledAt pgtype.Timestamptz,
	lastEventID string,
	lastOccurredAt, createdAt, updatedAt pgtype.Timestamptz,
) models.PaymentSubscription {
	return models.PaymentSubscription{
		Environment:          environment,
		SubscriptionID:       subscriptionID,
		UserID:               userID,
		CustomerID:           nullString(customerID),
		AddressID:            nullString(addressID),
		TransactionID:        nullString(transactionID),
		Status:               status,
		PriceID:              nullString(priceID),
		ScheduledAction:      nullString(scheduledAction),
		ScheduledEffectiveAt: nullTime(scheduledEffectiveAt),
		CancelRequestedAt:    nullTime(cancelRequestedAt),
		CurrentPeriodStart:   nullTime(currentPeriodStart),
		CurrentPeriodEnd:     nullTime(currentPeriodEnd),
		NextBilledAt:         nullTime(nextBilledAt),
		CanceledAt:           nullTime(canceledAt),
		LastEventID:          lastEventID,
		LastOccurredAt:       lastOccurredAt.Time,
		CreatedAt:            createdAt.Time,
		UpdatedAt:            updatedAt.Time,
	}
}
