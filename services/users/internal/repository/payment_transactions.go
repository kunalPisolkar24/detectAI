package repository

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/kunalPisolkar24/detectAI/services/users/internal/db/sqlc"
	"github.com/kunalPisolkar24/detectAI/services/users/internal/models"
)

type PaymentTransactionRepository interface {
	UpsertPaymentTransaction(ctx context.Context, transaction models.PaymentTransaction) error
	GetPaymentTransaction(ctx context.Context, environment, transactionID string) (models.PaymentTransaction, error)
	ListPaymentTransactionsForUser(ctx context.Context, userID uuid.UUID, limit int) ([]models.PaymentTransaction, error)
}

func (r *Postgres) UpsertPaymentTransaction(ctx context.Context, transaction models.PaymentTransaction) error {
	err := r.queries.UpsertPaymentTransaction(ctx, sqlc.UpsertPaymentTransactionParams{
		Environment:    transaction.Environment,
		TransactionID:  transaction.TransactionID,
		UserID:         uuidValue(transaction.UserID),
		SubscriptionID: text(transaction.SubscriptionID),
		CustomerID:     text(transaction.CustomerID),
		AddressID:      text(transaction.AddressID),
		Status:         transaction.Status,
		Origin:         text(transaction.Origin),
		InvoiceNumber:  text(transaction.InvoiceNumber),
		CurrencyCode:   transaction.CurrencyCode,
		SubtotalMinor:  transaction.SubtotalMinor,
		DiscountMinor:  transaction.DiscountMinor,
		TaxMinor:       transaction.TaxMinor,
		TotalMinor:     transaction.TotalMinor,
		BalanceMinor:   transaction.BalanceMinor,
		FeeMinor:       transaction.FeeMinor,
		EarningsMinor:  transaction.EarningsMinor,
		BilledAt:       nullableTimestamp(transaction.BilledAt),
		LastEventID:    transaction.LastEventID,
		LastOccurredAt: timestamp(transaction.LastOccurredAt),
	})
	return wrap("upsert payment transaction", err, models.ErrNotFound, nil)
}

func (r *Postgres) GetPaymentTransaction(ctx context.Context, environment, transactionID string) (models.PaymentTransaction, error) {
	row, err := r.queries.GetPaymentTransaction(ctx, sqlc.GetPaymentTransactionParams{
		Environment:   environment,
		TransactionID: transactionID,
	})
	if err != nil {
		return models.PaymentTransaction{}, wrap("get payment transaction", err, models.ErrNotFound, nil)
	}
	return paymentTransactionFrom(
		row.Environment, row.TransactionID, row.UserID,
		row.SubscriptionID, row.CustomerID, row.AddressID, row.Status,
		row.Origin, row.InvoiceNumber, row.CurrencyCode,
		row.SubtotalMinor, row.DiscountMinor, row.TaxMinor, row.TotalMinor,
		row.BalanceMinor, row.FeeMinor, row.EarningsMinor, row.BilledAt,
		row.LastEventID, row.LastOccurredAt, row.CreatedAt, row.UpdatedAt,
	), nil
}

func (r *Postgres) ListPaymentTransactionsForUser(ctx context.Context, userID uuid.UUID, limit int) ([]models.PaymentTransaction, error) {
	rows, err := r.queries.ListPaymentTransactionsForUser(ctx, sqlc.ListPaymentTransactionsForUserParams{
		UserID:     userID,
		BatchLimit: int32(limit),
	})
	if err != nil {
		return nil, wrap("list payment transactions for user", err, nil, nil)
	}
	transactions := make([]models.PaymentTransaction, 0, len(rows))
	for _, row := range rows {
		transactions = append(transactions, paymentTransactionFrom(
			row.Environment, row.TransactionID, row.UserID,
			row.SubscriptionID, row.CustomerID, row.AddressID, row.Status,
			row.Origin, row.InvoiceNumber, row.CurrencyCode,
			row.SubtotalMinor, row.DiscountMinor, row.TaxMinor, row.TotalMinor,
			row.BalanceMinor, row.FeeMinor, row.EarningsMinor, row.BilledAt,
			row.LastEventID, row.LastOccurredAt, row.CreatedAt, row.UpdatedAt,
		))
	}
	return transactions, nil
}

func paymentTransactionFrom(
	environment, transactionID string,
	userID uuid.UUID,
	subscriptionID, customerID, addressID, status, origin, invoiceNumber, currencyCode string,
	subtotalMinor, discountMinor, taxMinor, totalMinor, balanceMinor, feeMinor, earningsMinor int64,
	billedAt pgtype.Timestamptz,
	lastEventID string,
	lastOccurredAt, createdAt, updatedAt pgtype.Timestamptz,
) models.PaymentTransaction {
	return models.PaymentTransaction{
		Environment:    environment,
		TransactionID:  transactionID,
		UserID:         nullableUUID(userID),
		SubscriptionID: nullString(subscriptionID),
		CustomerID:     nullString(customerID),
		AddressID:      nullString(addressID),
		Status:         status,
		Origin:         nullString(origin),
		InvoiceNumber:  nullString(invoiceNumber),
		CurrencyCode:   currencyCode,
		SubtotalMinor:  subtotalMinor,
		DiscountMinor:  discountMinor,
		TaxMinor:       taxMinor,
		TotalMinor:     totalMinor,
		BalanceMinor:   balanceMinor,
		FeeMinor:       feeMinor,
		EarningsMinor:  earningsMinor,
		BilledAt:       nullTime(billedAt),
		LastEventID:    lastEventID,
		LastOccurredAt: lastOccurredAt.Time,
		CreatedAt:      createdAt.Time,
		UpdatedAt:      updatedAt.Time,
	}
}
