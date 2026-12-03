package repository

import (
	"context"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/kunalPisolkar24/detectAI/services/users/internal/db/sqlc"
	"github.com/kunalPisolkar24/detectAI/services/users/internal/models"
)

type PaymentAddressRepository interface {
	UpsertPaymentAddress(ctx context.Context, address models.PaymentAddress) error
	GetPaymentAddress(ctx context.Context, environment, addressID string) (models.PaymentAddress, error)
}

func (r *Postgres) UpsertPaymentAddress(ctx context.Context, address models.PaymentAddress) error {
	err := r.queries.UpsertPaymentAddress(ctx, sqlc.UpsertPaymentAddressParams{
		Environment:    address.Environment,
		AddressID:      address.AddressID,
		CustomerID:     address.CustomerID,
		CountryCode:    address.CountryCode,
		Region:         text(address.Region),
		City:           text(address.City),
		PostalCode:     text(address.PostalCode),
		Description:    text(address.Description),
		Status:         text(address.Status),
		LastEventID:    address.LastEventID,
		LastOccurredAt: timestamp(address.LastOccurredAt),
	})
	return wrap("upsert payment address", err, models.ErrNotFound, nil)
}

func (r *Postgres) GetPaymentAddress(ctx context.Context, environment, addressID string) (models.PaymentAddress, error) {
	row, err := r.queries.GetPaymentAddress(ctx, sqlc.GetPaymentAddressParams{
		Environment: environment,
		AddressID:   addressID,
	})
	if err != nil {
		return models.PaymentAddress{}, wrap("get payment address", err, models.ErrNotFound, nil)
	}
	return paymentAddressFrom(
		row.Environment, row.AddressID, row.CustomerID, row.CountryCode,
		row.Region, row.City, row.PostalCode, row.Description, row.Status,
		row.LastEventID, row.LastOccurredAt, row.CreatedAt, row.UpdatedAt,
	), nil
}

func paymentAddressFrom(
	environment, addressID, customerID, countryCode string,
	region, city, postalCode, description, status, lastEventID string,
	lastOccurredAt, createdAt, updatedAt pgtype.Timestamptz,
) models.PaymentAddress {
	return models.PaymentAddress{
		Environment:    environment,
		AddressID:      addressID,
		CustomerID:     customerID,
		CountryCode:    countryCode,
		Region:         nullString(region),
		City:           nullString(city),
		PostalCode:     nullString(postalCode),
		Description:    nullString(description),
		Status:         nullString(status),
		LastEventID:    lastEventID,
		LastOccurredAt: lastOccurredAt.Time,
		CreatedAt:      createdAt.Time,
		UpdatedAt:      updatedAt.Time,
	}
}
