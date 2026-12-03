// Package repository adapts the generated sqlc queries to the service's domain models.
package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/kunalPisolkar24/detectAI/services/users/internal/db/sqlc"
	"github.com/kunalPisolkar24/detectAI/services/users/internal/models"
)

type Postgres struct {
	queries sqlc.Querier
	pool    *pgxpool.Pool
	tx      pgx.Tx
}

type Repositories struct {
	Events        PaymentEventRepository
	Customers     PaymentCustomerRepository
	Addresses     PaymentAddressRepository
	Subscriptions PaymentSubscriptionRepository
	Transactions  PaymentTransactionRepository
	Usage         UsageCounterRepository
	scoped        *Postgres
}

func (r Repositories) WithSavepoint(ctx context.Context, fn func(Repositories) error) error {
	return r.scoped.WithSavepoint(ctx, fn)
}

type Transactor interface {
	WithTx(ctx context.Context, fn func(Repositories) error) error
}

var (
	_ UserRepository                = (*Postgres)(nil)
	_ AuthIdentityRepository        = (*Postgres)(nil)
	_ SessionRepository             = (*Postgres)(nil)
	_ PaymentCustomerRepository     = (*Postgres)(nil)
	_ PaymentAddressRepository      = (*Postgres)(nil)
	_ PaymentSubscriptionRepository = (*Postgres)(nil)
	_ PaymentTransactionRepository  = (*Postgres)(nil)
	_ PaymentEventRepository        = (*Postgres)(nil)
	_ UsageCounterRepository        = (*Postgres)(nil)
	_ Transactor                    = (*Postgres)(nil)
)

func New(queries sqlc.Querier, pool *pgxpool.Pool) *Postgres {
	return &Postgres{queries: queries, pool: pool}
}

func (r *Postgres) WithTx(ctx context.Context, fn func(Repositories) error) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("repository: begin transaction: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	scoped := New(sqlc.New(tx), r.pool)
	scoped.tx = tx
	if err := fn(newRepositories(scoped)); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func newRepositories(scoped *Postgres) Repositories {
	return Repositories{
		Events:        scoped,
		Customers:     scoped,
		Addresses:     scoped,
		Subscriptions: scoped,
		Transactions:  scoped,
		Usage:         scoped,
		scoped:        scoped,
	}
}

func (r *Postgres) WithSavepoint(ctx context.Context, fn func(Repositories) error) error {
	if r.tx == nil {
		return errors.New("repository: savepoint outside transaction")
	}
	savepoint, err := r.tx.Begin(ctx)
	if err != nil {
		return fmt.Errorf("repository: begin savepoint: %w", err)
	}
	scoped := New(sqlc.New(savepoint), r.pool)
	scoped.tx = savepoint
	if err := fn(newRepositories(scoped)); err != nil {
		_ = savepoint.Rollback(ctx)
		return err
	}
	return savepoint.Commit(ctx)
}

func wrap(op string, err error, notFound, conflict error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, pgx.ErrNoRows) && notFound != nil {
		return fmt.Errorf("repository: %s: %w: %w", op, notFound, err)
	}
	if pgErr, ok := errors.AsType[*pgconn.PgError](err); ok {
		switch pgErr.Code {
		case "23505":
			if conflict != nil {
				return fmt.Errorf("repository: %s: %w: %w", op, conflict, err)
			}
		case "23503":
			if notFound != nil {
				return fmt.Errorf("repository: %s: %w: %w", op, notFound, err)
			}
		}
	}
	if pgconn.Timeout(err) || pgconn.SafeToRetry(err) || errors.Is(err, context.Canceled) {
		return fmt.Errorf("repository: %s: %w: %w", op, models.ErrUnavailable, err)
	}
	return fmt.Errorf("repository: %s: %w", op, err)
}

func nullString(value string) sql.NullString {
	if value == "" {
		return sql.NullString{}
	}
	return sql.NullString{String: value, Valid: true}
}

func text(value sql.NullString) string {
	if !value.Valid {
		return ""
	}
	return value.String
}

func nullTime(value pgtype.Timestamptz) sql.NullTime {
	if !value.Valid {
		return sql.NullTime{}
	}
	return sql.NullTime{Time: value.Time, Valid: true}
}

func timestamp(value time.Time) pgtype.Timestamptz {
	return pgtype.Timestamptz{Time: value, Valid: true}
}

func date(value time.Time) pgtype.Date {
	return pgtype.Date{Time: value, Valid: true}
}

func nullableTimestamp(value sql.NullTime) pgtype.Timestamptz {
	return pgtype.Timestamptz{Time: value.Time, Valid: value.Valid}
}

func nullableUUID(value uuid.UUID) *uuid.UUID {
	if value == uuid.Nil {
		return nil
	}
	return &value
}

func uuidValue(value *uuid.UUID) uuid.UUID {
	if value == nil {
		return uuid.Nil
	}
	return *value
}

func interval(value time.Duration) pgtype.Interval {
	return pgtype.Interval{Microseconds: value.Microseconds(), Valid: true}
}
