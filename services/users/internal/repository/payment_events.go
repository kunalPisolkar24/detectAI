package repository

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/kunalPisolkar24/detectAI/services/users/internal/db/sqlc"
	"github.com/kunalPisolkar24/detectAI/services/users/internal/models"
)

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

func (r *Postgres) CreatePaymentEvent(ctx context.Context, event models.PaymentEvent) (bool, error) {
	inserted, err := r.queries.CreatePaymentEvent(ctx, sqlc.CreatePaymentEventParams{
		EventID:        event.EventID,
		Environment:    event.Environment,
		EventType:      event.EventType,
		OccurredAt:     timestamp(event.OccurredAt),
		NotificationID: text(event.NotificationID),
		Source:         event.Source,
		Status:         event.Status,
		UserID:         uuidValue(event.UserID),
		CustomerID:     text(event.CustomerID),
		SubscriptionID: text(event.SubscriptionID),
		TransactionID:  text(event.TransactionID),
		Payload:        event.Payload,
	})
	if err != nil {
		return false, wrap("create payment event", err, nil, nil)
	}
	return inserted, nil
}

func (r *Postgres) GetPaymentEvent(ctx context.Context, eventID string) (models.PaymentEvent, error) {
	row, err := r.queries.GetPaymentEvent(ctx, eventID)
	if err != nil {
		return models.PaymentEvent{}, wrap("get payment event", err, models.ErrNotFound, nil)
	}
	return paymentEventFrom(
		row.EventID, row.Environment, row.EventType, row.OccurredAt,
		row.NotificationID, row.Source, row.UserID,
		row.CustomerID, row.SubscriptionID, row.TransactionID, row.Payload,
		row.Status, row.Attempts, row.NextAttemptAt, row.ClaimedAt,
		row.LastError, row.AppliedAt, row.CreatedAt, row.UpdatedAt,
	), nil
}

func (r *Postgres) ClaimPaymentEvents(ctx context.Context, limit int, lease time.Duration) ([]models.PaymentEvent, error) {
	rows, err := r.queries.ClaimPaymentEvents(ctx, sqlc.ClaimPaymentEventsParams{
		BatchLimit: int32(limit),
		Lease:      interval(lease),
	})
	if err != nil {
		return nil, wrap("claim payment events", err, nil, nil)
	}
	events := make([]models.PaymentEvent, 0, len(rows))
	for _, row := range rows {
		events = append(events, paymentEventFrom(
			row.EventID, row.Environment, row.EventType, row.OccurredAt,
			row.NotificationID, row.Source, row.UserID,
			row.CustomerID, row.SubscriptionID, row.TransactionID, row.Payload,
			row.Status, row.Attempts, row.NextAttemptAt, row.ClaimedAt,
			row.LastError, row.AppliedAt, row.CreatedAt, row.UpdatedAt,
		))
	}
	return events, nil
}

func (r *Postgres) MarkPaymentEventApplied(ctx context.Context, eventID string, appliedAt time.Time) error {
	return wrap("mark payment event applied", r.queries.MarkPaymentEventApplied(ctx, sqlc.MarkPaymentEventAppliedParams{
		EventID:   eventID,
		AppliedAt: timestamp(appliedAt),
	}), nil, nil)
}

func (r *Postgres) MarkPaymentEventFailed(ctx context.Context, eventID, failure string, nextAttemptAt time.Time) error {
	return wrap("mark payment event failed", r.queries.MarkPaymentEventFailed(ctx, sqlc.MarkPaymentEventFailedParams{
		EventID:       eventID,
		Failure:       failure,
		NextAttemptAt: timestamp(nextAttemptAt),
	}), nil, nil)
}

func (r *Postgres) SetPaymentEventStatus(ctx context.Context, eventID, status string) error {
	return wrap("set payment event status", r.queries.SetPaymentEventStatus(ctx, sqlc.SetPaymentEventStatusParams{
		EventID:     eventID,
		EventStatus: status,
	}), nil, nil)
}

func (r *Postgres) ReleasePaymentEvent(ctx context.Context, eventID string) error {
	return wrap("release payment event", r.queries.ReleasePaymentEvent(ctx, eventID), nil, nil)
}

func (r *Postgres) CleanupPaymentEvents(ctx context.Context, olderThan time.Duration, limit int) (int, error) {
	deleted, err := r.queries.CleanupPaymentEvents(ctx, sqlc.CleanupPaymentEventsParams{
		OlderThan:  interval(olderThan),
		BatchLimit: int32(limit),
	})
	if err != nil {
		return 0, wrap("cleanup payment events", err, nil, nil)
	}
	return int(deleted), nil
}

func paymentEventFrom(
	eventID, environment, eventType string,
	occurredAt pgtype.Timestamptz,
	notificationID, source string,
	userID uuid.UUID,
	customerID, subscriptionID, transactionID string,
	payload []byte,
	status string,
	attempts int32,
	nextAttemptAt, claimedAt pgtype.Timestamptz,
	lastError string,
	appliedAt, createdAt, updatedAt pgtype.Timestamptz,
) models.PaymentEvent {
	return models.PaymentEvent{
		EventID:        eventID,
		Environment:    environment,
		EventType:      eventType,
		OccurredAt:     occurredAt.Time,
		NotificationID: nullString(notificationID),
		Source:         source,
		UserID:         nullableUUID(userID),
		CustomerID:     nullString(customerID),
		SubscriptionID: nullString(subscriptionID),
		TransactionID:  nullString(transactionID),
		Payload:        payload,
		Status:         status,
		Attempts:       int(attempts),
		NextAttemptAt:  nextAttemptAt.Time,
		ClaimedAt:      nullTime(claimedAt),
		LastError:      nullString(lastError),
		AppliedAt:      nullTime(appliedAt),
		CreatedAt:      createdAt.Time,
		UpdatedAt:      updatedAt.Time,
	}
}
