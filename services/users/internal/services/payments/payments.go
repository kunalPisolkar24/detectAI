package payments

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/kunalPisolkar24/detectAI/services/users/internal/models"
	paymentmodels "github.com/kunalPisolkar24/detectAI/services/users/internal/models/payments"
	"github.com/kunalPisolkar24/detectAI/services/users/internal/repository"
	"github.com/kunalPisolkar24/detectAI/services/users/internal/services"
)

const (
	maxPaymentBatch  = 10000
	maxPaymentEvents = 5

	statusReceived = "received"
	statusOrphan   = "orphan"
	statusFailed   = "failed"
	statusApplied  = "applied"
	statusStale    = "stale"
	statusIgnored  = "ignored"
	statusCanceled = "canceled"

	outcomeApplied  = "applied"
	outcomeStale    = "stale"
	outcomeIgnored  = "ignored"
	outcomeRetried  = "retried"
	outcomeOrphaned = "orphaned"
)

var errNoMoreEvents = errors.New("services: no more payment events")

type PaymentBatchResult struct {
	Applied  int
	Stale    int
	Ignored  int
	Retried  int
	Orphaned int
}

type PaymentService struct {
	tx            repository.Transactor
	events        repository.PaymentEventRepository
	subscriptions repository.PaymentSubscriptionRepository
	cache         services.UserCacheInvalidator
	telemetry     outcomeRecorder
}

func (s *PaymentService) IngestEvent(ctx context.Context, event paymentmodels.PaymentEvent) (bool, error) {
	if reason := validateIngestPayload(event); reason != "" {
		slog.Warn("services: ingest payment event rejected", "event_id", event.EventID, "event_type", event.EventType, "reason", reason)
		return false, services.ErrInvalidInput
	}
	if event.UserID == nil {
		event.Status = statusOrphan
	} else {
		event.Status = statusReceived
	}
	inserted, err := s.events.CreatePaymentEvent(ctx, event)
	if err != nil {
		return false, fmt.Errorf("services: ingest payment event: %w", err)
	}
	return inserted, nil
}

func (s *PaymentService) ProcessBatch(ctx context.Context, batchLimit int, lease time.Duration) (PaymentBatchResult, error) {
	var result PaymentBatchResult
	if batchLimit < 1 || batchLimit > maxPaymentBatch || lease <= 0 {
		return result, services.ErrInvalidInput
	}
	for range batchLimit {
		var userID *uuid.UUID
		var outcome string
		err := s.tx.WithTx(ctx, func(tx repository.Repositories) error {
			claimed, err := tx.Events.ClaimPaymentEvents(ctx, 1, lease)
			if err != nil {
				return err
			}
			if len(claimed) == 0 {
				return errNoMoreEvents
			}
			var resolved *uuid.UUID
			outcome, resolved, err = s.processEvent(ctx, tx, claimed[0])
			userID = resolved
			if err != nil {
				return err
			}
			switch outcome {
			case outcomeApplied:
				result.Applied++
			case outcomeStale:
				result.Stale++
			case outcomeIgnored:
				result.Ignored++
			case outcomeRetried:
				result.Retried++
			case outcomeOrphaned:
				result.Orphaned++
			}
			return nil
		})
		if errors.Is(err, errNoMoreEvents) {
			break
		}
		if err != nil {
			return result, fmt.Errorf("services: process payment batch: %w", err)
		}
		if userID != nil {
			s.invalidate(ctx, *userID)
		}
		s.recordOutcome(outcome)
	}
	return result, nil
}

func (s *PaymentService) recordOutcome(outcome string) {
	if s.telemetry != nil && outcome != "" {
		s.telemetry.RecordPaymentEventOutcome(outcome)
	}
}

func (s *PaymentService) Sweep(ctx context.Context, environment string, batchLimit int, sweepTime time.Time) (int, error) {
	if batchLimit < 1 || batchLimit > maxPaymentBatch || sweepTime.IsZero() {
		return 0, services.ErrInvalidInput
	}
	affected := make(map[uuid.UUID]struct{})
	canceled := 0
	err := s.tx.WithTx(ctx, func(tx repository.Repositories) error {
		rows, err := tx.Subscriptions.ListDuePaymentSubscriptions(ctx, environment, sweepTime, batchLimit)
		if err != nil {
			return err
		}
		for _, row := range rows {
			if row.LastOccurredAt.After(sweepTime) {
				continue
			}
			row.Status = statusCanceled
			row.CanceledAt = sql.NullTime{Time: sweepTime, Valid: true}
			row.ScheduledAction = sql.NullString{}
			row.ScheduledEffectiveAt = sql.NullTime{}
			row.LastOccurredAt = sweepTime
			if err := tx.Subscriptions.UpsertPaymentSubscription(ctx, row); err != nil {
				return err
			}
			affected[row.UserID] = struct{}{}
			canceled++
		}
		return nil
	})
	if err != nil {
		return 0, fmt.Errorf("services: sweep payment subscriptions: %w", err)
	}
	for id := range affected {
		s.invalidate(ctx, id)
	}
	return canceled, nil
}

func (s *PaymentService) Cleanup(ctx context.Context, olderThan time.Duration, batchLimit int) (int, error) {
	if batchLimit < 1 || batchLimit > maxPaymentBatch || olderThan <= 0 {
		return 0, services.ErrInvalidInput
	}
	deleted, err := s.events.CleanupPaymentEvents(ctx, olderThan, batchLimit)
	if err != nil {
		return 0, fmt.Errorf("services: cleanup payment events: %w", err)
	}
	return deleted, nil
}

func (s *PaymentService) invalidate(ctx context.Context, id uuid.UUID) {
	if err := s.cache.Invalidate(ctx, id); err != nil {
		slog.Warn("services: payment cache invalidation failed", "error", err, "user_id", id)
	}
}

func (s *PaymentService) processEvent(ctx context.Context, tx repository.Repositories, event paymentmodels.PaymentEvent) (string, *uuid.UUID, error) {
	if event.Attempts >= maxPaymentEvents {
		if err := tx.Events.SetPaymentEventStatus(ctx, event.EventID, statusIgnored); err != nil {
			return "", nil, err
		}
		return outcomeIgnored, event.UserID, nil
	}

	parsed, err := parsePaddleEvent(event.Payload)
	if err != nil {
		return s.retry(ctx, tx, event, "malformed payload", outcomeRetried)
	}

	userID, err := s.resolveUser(ctx, tx, event, parsed)
	if err != nil {
		return "", nil, err
	}
	if userID == nil {
		return s.retry(ctx, tx, event, "user not resolved", outcomeOrphaned)
	}

	var outcome string
	err = tx.WithSavepoint(ctx, func(sp repository.Repositories) error {
		switch {
		case isSubscriptionEvent(event.EventType):
			outcome, err = s.applySubscription(ctx, sp, event, parsed, userID)
		case strings.HasPrefix(event.EventType, "transaction."):
			outcome, err = s.applyTransaction(ctx, sp, event, parsed, userID)
		case strings.HasPrefix(event.EventType, "customer."):
			outcome, err = s.applyCustomer(ctx, sp, event, parsed, userID)
		default:
			if err := sp.Events.SetPaymentEventStatus(ctx, event.EventID, statusIgnored); err != nil {
				return err
			}
			outcome = outcomeIgnored
		}
		return err
	})
	if err != nil {
		if isDomainError(err) {
			return s.retry(ctx, tx, event, err.Error(), outcomeRetried)
		}
		return "", userID, err
	}
	if outcome == outcomeStale || outcome == outcomeIgnored || outcome == outcomeRetried || outcome == outcomeOrphaned {
		return outcome, userID, nil
	}
	if err := tx.Events.MarkPaymentEventApplied(ctx, event.EventID, time.Now().UTC()); err != nil {
		return "", nil, err
	}
	return outcomeApplied, userID, nil
}

func isDomainError(err error) bool {
	return errors.Is(err, models.ErrNotFound) || errors.Is(err, models.ErrConflict)
}

func (s *PaymentService) resolveUser(ctx context.Context, tx repository.Repositories, event paymentmodels.PaymentEvent, parsed paddleEvent) (*uuid.UUID, error) {
	if event.UserID != nil {
		return event.UserID, nil
	}
	if parsed.UserID != "" {
		if id, err := uuid.Parse(parsed.UserID); err == nil {
			return &id, nil
		}
	}
	if event.CustomerID.Valid {
		customer, err := tx.Customers.GetPaymentCustomer(ctx, event.Environment, event.CustomerID.String)
		if err == nil {
			id := customer.UserID
			return &id, nil
		}
		if !errors.Is(err, models.ErrNotFound) {
			return nil, err
		}
	}
	return nil, nil
}

func (s *PaymentService) applySubscription(ctx context.Context, tx repository.Repositories, event paymentmodels.PaymentEvent, parsed paddleEvent, userID *uuid.UUID) (string, error) {
	subscriptionID := firstNonEmpty(parsed.SubscriptionID, event.SubscriptionID.String)
	if subscriptionID == "" {
		outcome, _, err := s.retry(ctx, tx, event, "missing subscription id", outcomeRetried)
		return outcome, err
	}

	desired := parsed.Status
	if event.EventType == eventSubscriptionCanceled || event.EventType == eventUserCancel {
		desired = statusCanceled
	}

	current, err := tx.Subscriptions.GetPaymentSubscription(ctx, event.Environment, subscriptionID)
	if err != nil && !errors.Is(err, models.ErrNotFound) {
		return "", err
	}

	if errors.Is(err, models.ErrNotFound) {
		if desired != "active" && desired != "trialing" {
			outcome, _, err := s.retry(ctx, tx, event, "subscription not present yet", outcomeOrphaned)
			return outcome, err
		}
		current = paymentmodels.PaymentSubscription{
			Environment:    event.Environment,
			SubscriptionID: subscriptionID,
			UserID:         *userID,
			Status:         desired,
		}
	} else {
		if staleEvent(event.OccurredAt, current.LastOccurredAt, current.Status, desired) {
			if err := tx.Events.SetPaymentEventStatus(ctx, event.EventID, statusStale); err != nil {
				return "", err
			}
			return outcomeStale, nil
		}
		if !validTransition(current.Status, desired) {
			if err := tx.Events.SetPaymentEventStatus(ctx, event.EventID, statusIgnored); err != nil {
				return "", err
			}
			return outcomeIgnored, nil
		}
	}

	current.UserID = *userID
	if parsed.CustomerID != "" {
		current.CustomerID = sql.NullString{String: parsed.CustomerID, Valid: true}
	}
	if parsed.PriceID != "" {
		current.PriceID = sql.NullString{String: parsed.PriceID, Valid: true}
	}
	current.Status = desired
	current.ScheduledAction = sql.NullString{String: parsed.ScheduledAction, Valid: parsed.ScheduledAction != ""}
	current.ScheduledEffectiveAt = nullTimeValue(parsed.ScheduledEffectiveAt)
	if event.EventType == eventUserCancel {
		at := event.OccurredAt
		if !parsed.CanceledAt.IsZero() {
			at = parsed.CanceledAt
		}
		current.CancelRequestedAt = nullTimeValue(at)
	}
	if !parsed.CurrentPeriodEnd.IsZero() {
		current.CurrentPeriodEnd = nullTimeValue(parsed.CurrentPeriodEnd)
	}
	if desired == statusCanceled {
		at := event.OccurredAt
		if !parsed.CanceledAt.IsZero() {
			at = parsed.CanceledAt
		}
		current.CanceledAt = nullTimeValue(at)
	}
	current.LastEventID = event.EventID
	current.LastOccurredAt = event.OccurredAt
	if err := tx.Subscriptions.UpsertPaymentSubscription(ctx, current); err != nil {
		return "", err
	}
	return outcomeApplied, nil
}

func (s *PaymentService) applyTransaction(ctx context.Context, tx repository.Repositories, event paymentmodels.PaymentEvent, parsed paddleEvent, userID *uuid.UUID) (string, error) {
	transactionID := firstNonEmpty(parsed.TransactionID, event.TransactionID.String)
	if transactionID == "" || parsed.Status == "" || parsed.CurrencyCode == "" {
		outcome, _, err := s.retry(ctx, tx, event, "incomplete transaction event", outcomeRetried)
		return outcome, err
	}
	transaction := paymentmodels.PaymentTransaction{
		Environment:    event.Environment,
		TransactionID:  transactionID,
		UserID:         userID,
		SubscriptionID: nullableStringValue(parsed.SubscriptionID),
		CustomerID:     nullableStringValue(parsed.CustomerID),
		Status:         parsed.Status,
		CurrencyCode:   parsed.CurrencyCode,
		SubtotalMinor:  parsed.SubtotalMinor,
		DiscountMinor:  parsed.DiscountMinor,
		TaxMinor:       parsed.TaxMinor,
		TotalMinor:     parsed.TotalMinor,
		BilledAt:       nullTimeValue(parsed.BilledAt),
		LastEventID:    event.EventID,
		LastOccurredAt: event.OccurredAt,
	}
	if !transaction.BilledAt.Valid {
		transaction.BilledAt = nullTimeValue(event.OccurredAt)
	}
	if err := tx.Transactions.UpsertPaymentTransaction(ctx, transaction); err != nil {
		return "", err
	}
	return outcomeApplied, nil
}

func (s *PaymentService) applyCustomer(ctx context.Context, tx repository.Repositories, event paymentmodels.PaymentEvent, parsed paddleEvent, userID *uuid.UUID) (string, error) {
	customerID := firstNonEmpty(parsed.CustomerID, event.CustomerID.String)
	if customerID == "" {
		outcome, _, err := s.retry(ctx, tx, event, "missing customer id", outcomeRetried)
		return outcome, err
	}
	customer := paymentmodels.PaymentCustomer{
		Environment:    event.Environment,
		CustomerID:     customerID,
		UserID:         *userID,
		Email:          nullableStringValue(parsed.Email),
		Status:         nullableStringValue(parsed.Status),
		LastEventID:    event.EventID,
		LastOccurredAt: event.OccurredAt,
	}
	if err := tx.Customers.UpsertPaymentCustomer(ctx, customer); err != nil {
		return "", err
	}
	return outcomeApplied, nil
}

func (s *PaymentService) retry(ctx context.Context, tx repository.Repositories, event paymentmodels.PaymentEvent, reason, outcome string) (string, *uuid.UUID, error) {
	next := time.Now().UTC().Add(retryDelay(event.Attempts))
	if err := tx.Events.MarkPaymentEventFailed(ctx, event.EventID, reason, next); err != nil {
		return "", nil, err
	}
	return outcome, event.UserID, nil
}

func nullableStringValue(value string) sql.NullString {
	return sql.NullString{String: value, Valid: value != ""}
}

func nullTimeValue(value time.Time) sql.NullTime {
	return sql.NullTime{Time: value, Valid: !value.IsZero()}
}
