package payments

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/kunalPisolkar24/detectAI/services/users/internal/models"
	paymentmodels "github.com/kunalPisolkar24/detectAI/services/users/internal/models/payments"
	"github.com/kunalPisolkar24/detectAI/services/users/internal/platform/db/sqlc"
	"github.com/kunalPisolkar24/detectAI/services/users/internal/repository/pgutil"
)

func (r *PaymentStore) UpsertPaymentSubscription(ctx context.Context, subscription paymentmodels.PaymentSubscription) error {
	err := r.queries.UpsertPaymentSubscription(ctx, sqlc.UpsertPaymentSubscriptionParams{
		Environment:          subscription.Environment,
		SubscriptionID:       subscription.SubscriptionID,
		UserID:               subscription.UserID,
		CustomerID:           pgutil.Text(subscription.CustomerID),
		AddressID:            pgutil.Text(subscription.AddressID),
		TransactionID:        pgutil.Text(subscription.TransactionID),
		Status:               subscription.Status,
		PriceID:              pgutil.Text(subscription.PriceID),
		ScheduledAction:      pgutil.Text(subscription.ScheduledAction),
		ScheduledEffectiveAt: pgutil.NullableTimestamp(subscription.ScheduledEffectiveAt),
		CancelRequestedAt:    pgutil.NullableTimestamp(subscription.CancelRequestedAt),
		CurrentPeriodStart:   pgutil.NullableTimestamp(subscription.CurrentPeriodStart),
		CurrentPeriodEnd:     pgutil.NullableTimestamp(subscription.CurrentPeriodEnd),
		NextBilledAt:         pgutil.NullableTimestamp(subscription.NextBilledAt),
		CanceledAt:           pgutil.NullableTimestamp(subscription.CanceledAt),
		LastEventID:          subscription.LastEventID,
		LastOccurredAt:       pgutil.Timestamp(subscription.LastOccurredAt),
	})
	return pgutil.Wrap("upsert payment subscription", err, models.ErrNotFound, nil)
}

func (r *PaymentStore) GetPaymentSubscription(ctx context.Context, environment, subscriptionID string) (paymentmodels.PaymentSubscription, error) {
	row, err := r.queries.GetPaymentSubscription(ctx, sqlc.GetPaymentSubscriptionParams{
		Environment:    environment,
		SubscriptionID: subscriptionID,
	})
	if err != nil {
		return paymentmodels.PaymentSubscription{}, pgutil.Wrap("get payment subscription", err, models.ErrNotFound, nil)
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

func (r *PaymentStore) ListPaymentSubscriptionsForUser(ctx context.Context, userID uuid.UUID) ([]paymentmodels.PaymentSubscription, error) {
	rows, err := r.queries.ListPaymentSubscriptionsForUser(ctx, userID)
	if err != nil {
		return nil, pgutil.Wrap("list payment subscriptions for user", err, nil, nil)
	}
	subscriptions := make([]paymentmodels.PaymentSubscription, 0, len(rows))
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

func (r *PaymentStore) ListDuePaymentSubscriptions(ctx context.Context, environment string, sweepTime time.Time, limit int) ([]paymentmodels.PaymentSubscription, error) {
	rows, err := r.queries.ListDuePaymentSubscriptions(ctx, sqlc.ListDuePaymentSubscriptionsParams{
		Environment: environment,
		SweepTime:   pgutil.Timestamp(sweepTime),
		BatchLimit:  int32(limit),
	})
	if err != nil {
		return nil, pgutil.Wrap("list due payment subscriptions", err, nil, nil)
	}
	subscriptions := make([]paymentmodels.PaymentSubscription, 0, len(rows))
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
) paymentmodels.PaymentSubscription {
	return paymentmodels.PaymentSubscription{
		Environment:          environment,
		SubscriptionID:       subscriptionID,
		UserID:               userID,
		CustomerID:           pgutil.NullString(customerID),
		AddressID:            pgutil.NullString(addressID),
		TransactionID:        pgutil.NullString(transactionID),
		Status:               status,
		PriceID:              pgutil.NullString(priceID),
		ScheduledAction:      pgutil.NullString(scheduledAction),
		ScheduledEffectiveAt: pgutil.NullTime(scheduledEffectiveAt),
		CancelRequestedAt:    pgutil.NullTime(cancelRequestedAt),
		CurrentPeriodStart:   pgutil.NullTime(currentPeriodStart),
		CurrentPeriodEnd:     pgutil.NullTime(currentPeriodEnd),
		NextBilledAt:         pgutil.NullTime(nextBilledAt),
		CanceledAt:           pgutil.NullTime(canceledAt),
		LastEventID:          lastEventID,
		LastOccurredAt:       lastOccurredAt.Time,
		CreatedAt:            createdAt.Time,
		UpdatedAt:            updatedAt.Time,
	}
}
