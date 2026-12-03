package repository

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/kunalPisolkar24/detectAI/services/users/internal/db/sqlc"
	"github.com/kunalPisolkar24/detectAI/services/users/internal/models"
)

type PaymentCustomerRepository interface {
	UpsertPaymentCustomer(ctx context.Context, customer models.PaymentCustomer) error
	GetPaymentCustomer(ctx context.Context, environment, customerID string) (models.PaymentCustomer, error)
	ListPaymentCustomersForUser(ctx context.Context, userID uuid.UUID) ([]models.PaymentCustomer, error)
}

func (r *Postgres) UpsertPaymentCustomer(ctx context.Context, customer models.PaymentCustomer) error {
	err := r.queries.UpsertPaymentCustomer(ctx, sqlc.UpsertPaymentCustomerParams{
		Environment:    customer.Environment,
		CustomerID:     customer.CustomerID,
		UserID:         customer.UserID,
		Email:          text(customer.Email),
		Status:         text(customer.Status),
		LastEventID:    customer.LastEventID,
		LastOccurredAt: timestamp(customer.LastOccurredAt),
	})
	return wrap("upsert payment customer", err, models.ErrNotFound, models.ErrConflict)
}

func (r *Postgres) GetPaymentCustomer(ctx context.Context, environment, customerID string) (models.PaymentCustomer, error) {
	row, err := r.queries.GetPaymentCustomer(ctx, sqlc.GetPaymentCustomerParams{
		Environment: environment,
		CustomerID:  customerID,
	})
	if err != nil {
		return models.PaymentCustomer{}, wrap("get payment customer", err, models.ErrNotFound, nil)
	}
	return paymentCustomerFrom(
		row.Environment, row.CustomerID, row.UserID, row.Email, row.Status,
		row.LastEventID, row.LastOccurredAt, row.CreatedAt, row.UpdatedAt,
	), nil
}

func (r *Postgres) ListPaymentCustomersForUser(ctx context.Context, userID uuid.UUID) ([]models.PaymentCustomer, error) {
	rows, err := r.queries.ListPaymentCustomersForUser(ctx, userID)
	if err != nil {
		return nil, wrap("list payment customers for user", err, nil, nil)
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
		Email:          nullString(email),
		Status:         nullString(status),
		LastEventID:    lastEventID,
		LastOccurredAt: lastOccurredAt.Time,
		CreatedAt:      createdAt.Time,
		UpdatedAt:      updatedAt.Time,
	}
}
