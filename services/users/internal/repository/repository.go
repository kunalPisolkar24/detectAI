// Package repository adapts the generated sqlc queries to the service's domain models.
package repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/kunalPisolkar24/detectAI/services/users/internal/platform/db/sqlc"
	"github.com/kunalPisolkar24/detectAI/services/users/internal/repository/auth"
	"github.com/kunalPisolkar24/detectAI/services/users/internal/repository/payments"
	"github.com/kunalPisolkar24/detectAI/services/users/internal/repository/usage"
)

type Postgres struct {
	*auth.AuthStore
	*payments.PaymentStore
	*usage.UsageStore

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
	Methods       PaymentMethodRepository
	Usage         UsageCounterRepository
	scoped        *Postgres
}

func (r Repositories) WithSavepoint(ctx context.Context, fn func(Repositories) error) error {
	if r.scoped == nil {
		return fn(r)
	}
	return r.scoped.WithSavepoint(ctx, fn)
}

type Transactor interface {
	WithTx(ctx context.Context, fn func(Repositories) error) error
}

var (
	_ UserRepository                = (*auth.AuthStore)(nil)
	_ AuthIdentityRepository        = (*auth.AuthStore)(nil)
	_ SessionRepository             = (*auth.AuthStore)(nil)
	_ PaymentCustomerRepository     = (*payments.PaymentStore)(nil)
	_ PaymentAddressRepository      = (*payments.PaymentStore)(nil)
	_ PaymentSubscriptionRepository = (*payments.PaymentStore)(nil)
	_ PaymentTransactionRepository  = (*payments.PaymentStore)(nil)
	_ PaymentMethodRepository       = (*payments.PaymentStore)(nil)
	_ PaymentEventRepository        = (*payments.PaymentStore)(nil)
	_ UsageCounterRepository        = (*usage.UsageStore)(nil)
	_ Transactor                    = (*Postgres)(nil)
)

func New(queries sqlc.Querier, pool *pgxpool.Pool) *Postgres {
	return &Postgres{
		AuthStore:    auth.NewStore(queries),
		PaymentStore: payments.NewStore(queries),
		UsageStore:   usage.NewStore(queries),
		queries:      queries,
		pool:         pool,
	}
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
		Methods:       scoped,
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
