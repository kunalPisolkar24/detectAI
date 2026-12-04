package payments

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/kunalPisolkar24/detectAI/services/users/internal/db/sqlc"
	"github.com/kunalPisolkar24/detectAI/services/users/internal/models"
	"github.com/kunalPisolkar24/detectAI/services/users/internal/repository/pgutil"
)

func (r *PaymentStore) UpsertPaymentCustomer(ctx context.Context, customer models.PaymentCustomer) error {
	err := r.queries.UpsertPaymentCustomer(ctx, sqlc.UpsertPaymentCustomerParams{
		Environment:    customer.Environment,
		CustomerID:     customer.CustomerID,
		UserID:         customer.UserID,
		Email:          pgutil.Text(customer.Email),
		Status:         pgutil.Text(customer.Status),
		LastEventID:    customer.LastEventID,
		LastOccurredAt: pgutil.Timestamp(customer.LastOccurredAt),
	})
	return pgutil.Wrap("upsert payment customer", err, models.ErrNotFound, models.ErrConflict)
}

func (r *PaymentStore) GetPaymentCustomer(ctx context.Context, environment, customerID string) (models.PaymentCustomer, error) {
	row, err := r.queries.GetPaymentCustomer(ctx, sqlc.GetPaymentCustomerParams{
		Environment: environment,
		CustomerID:  customerID,
	})
	if err != nil {
		return models.PaymentCustomer{}, pgutil.Wrap("get payment customer", err, models.ErrNotFound, nil)
	}
	return paymentCustomerFrom(
		row.Environment, row.CustomerID, row.UserID, row.Email, row.Status,
		row.LastEventID, row.LastOccurredAt, row.CreatedAt, row.UpdatedAt,
	), nil
}

func (r *PaymentStore) ListPaymentCustomersForUser(ctx context.Context, userID uuid.UUID) ([]models.PaymentCustomer, error) {
	rows, err := r.queries.ListPaymentCustomersForUser(ctx, userID)
	if err != nil {
		return nil, pgutil.Wrap("list payment customers for user", err, nil, nil)
	}
	customers := make([]models.PaymentCustomer, 0, len(rows))
	for _, row := range rows {
		customers = append(customers, paymentCustomerFrom(
			row.Environment, row.CustomerID, row.UserID, row.Email, row.Status,
			row.LastEventID, row.LastOccurredAt, row.CreatedAt, row.UpdatedAt,
		))
	}
	return customers, nil
}

func paymentCustomerFrom(
	environment, customerID string,
	userID uuid.UUID,
	email, status, lastEventID string,
	lastOccurredAt, createdAt, updatedAt pgtype.Timestamptz,
) models.PaymentCustomer {
	return models.PaymentCustomer{
		Environment:    environment,
		CustomerID:     customerID,
		UserID:         userID,
		Email:          pgutil.NullString(email),
		Status:         pgutil.NullString(status),
		LastEventID:    lastEventID,
		LastOccurredAt: lastOccurredAt.Time,
		CreatedAt:      createdAt.Time,
		UpdatedAt:      updatedAt.Time,
	}
}
