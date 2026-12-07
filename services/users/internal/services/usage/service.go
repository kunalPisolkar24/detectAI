// Package usage resolves daily analysis limits (premium-aware) and holds
// the gate and accounting used by the inference facade. Failures fail open:
// only a definitive exhausted allowance refuses work.
package usage

import (
	"context"
	"log/slog"
	"time"

	"github.com/google/uuid"

	paymentmodels "github.com/kunalPisolkar24/detectAI/services/users/internal/models/payments"
	usagemodels "github.com/kunalPisolkar24/detectAI/services/users/internal/models/usage"
	"github.com/kunalPisolkar24/detectAI/services/users/internal/platform/observability"
	"github.com/kunalPisolkar24/detectAI/services/users/internal/services"
)

const (
	statusActive   = "active"
	statusTrialing = "trialing"
)

type Counter interface {
	ConsumeUsage(ctx context.Context, userID uuid.UUID, day time.Time, limit int) (usagemodels.UsageDecision, error)
	GetUsage(ctx context.Context, userID uuid.UUID, day time.Time, limit int) (usagemodels.Usage, error)
}

type Subscriptions interface {
	ListPaymentSubscriptionsForUser(ctx context.Context, userID uuid.UUID) ([]paymentmodels.PaymentSubscription, error)
}

type View struct {
	DailyCount int
	TotalCount int64
	Remaining  int
	DailyLimit int
	Premium    bool
}

type Service struct {
	counter       Counter
	subscriptions Subscriptions
	dailyLimit    int
	logger        *slog.Logger
	telemetry     observability.Telemetry
}

func NewService(counter Counter, subscriptions Subscriptions, dailyLimit int, telemetry observability.Telemetry) *Service {
	return &Service{
		counter:       counter,
		subscriptions: subscriptions,
		dailyLimit:    dailyLimit,
		logger:        slog.Default(),
		telemetry:     telemetry,
	}
}

// Check refuses only when the caller's daily allowance is definitively
// exhausted. Store failures fail open.
func (s *Service) Check(ctx context.Context, userID uuid.UUID) error {
	limit, premium, err := s.effectiveLimit(ctx, userID)
	if err != nil {
		s.logger.WarnContext(ctx, "usage: limit resolution failed open", "user_id", userID, "error", err)
		return nil
	}
	if premium || limit <= 0 {
		return nil
	}
	usage, err := s.counter.GetUsage(ctx, userID, today(), limit)
	if err != nil {
		s.logger.WarnContext(ctx, "usage: gate check failed open", "user_id", userID, "error", err)
		return nil
	}
	if usage.Remaining == 0 {
		if s.telemetry != nil {
			s.telemetry.RecordUsageRefusal()
		}
		return services.ErrLimitExceeded
	}
	return nil
}

// Charge records one successful analysis. Failures are logged and dropped;
// they never fail the completed work.
func (s *Service) Charge(ctx context.Context, userID uuid.UUID) {
	limit, premium, err := s.effectiveLimit(ctx, userID)
	if err != nil {
		s.logger.WarnContext(ctx, "usage: limit resolution failed, charging at configured limit", "user_id", userID, "error", err)
		limit, premium = s.dailyLimit, false
	}
	if _, err := s.counter.ConsumeUsage(ctx, userID, today(), limit); err != nil {
		s.logger.WarnContext(ctx, "usage: charge failed", "user_id", userID, "error", err)
		return
	}
	if s.telemetry != nil {
		s.telemetry.RecordUsageCharge(premium)
	}
}

// Usage returns the caller's allowance snapshot for display.
func (s *Service) Usage(ctx context.Context, userID uuid.UUID) (View, error) {
	limit, premium, err := s.effectiveLimit(ctx, userID)
	if err != nil {
		s.logger.WarnContext(ctx, "usage: limit resolution failed, reporting configured limit", "user_id", userID, "error", err)
		limit, premium = s.dailyLimit, false
	}
	usage, err := s.counter.GetUsage(ctx, userID, today(), limit)
	if err != nil {
		return View{}, err
	}
	effectiveLimit := limit
	if premium {
		effectiveLimit = 0
	}
	return View{
		DailyCount: usage.DailyCount,
		TotalCount: usage.TotalCount,
		Remaining:  usage.Remaining,
		DailyLimit: effectiveLimit,
		Premium:    premium,
	}, nil
}

// effectiveLimit resolves the caller's daily limit: 0 (with premium=true)
// when an active or trialing subscription makes the caller premium,
// otherwise the configured limit.
func (s *Service) effectiveLimit(ctx context.Context, userID uuid.UUID) (limit int, premium bool, err error) {
	if s.subscriptions == nil {
		return s.dailyLimit, false, nil
	}
	subscriptions, err := s.subscriptions.ListPaymentSubscriptionsForUser(ctx, userID)
	if err != nil {
		return 0, false, err
	}
	for _, subscription := range subscriptions {
		if subscription.Status == statusActive || subscription.Status == statusTrialing {
			return 0, true, nil
		}
	}
	return s.dailyLimit, false, nil
}

func today() time.Time {
	now := time.Now().UTC()
	return time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
}
