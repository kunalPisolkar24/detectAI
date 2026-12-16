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
	"github.com/kunalPisolkar24/detectAI/services/users/internal/platform/client/paddle"
	"github.com/kunalPisolkar24/detectAI/services/users/internal/services"
)

func (s *PaymentService) CancelSubscription(ctx context.Context, userID uuid.UUID, effectiveFrom services.EffectiveFrom) (services.SubscriptionView, error) {
	const op = "cancel subscription"
	if !validEffectiveFrom(effectiveFrom) {
		return services.SubscriptionView{}, invalidErr(op)
	}
	sub, err := s.loadCurrentForMutation(ctx, userID, op)
	if err != nil {
		return services.SubscriptionView{}, err
	}
	if sub.Status == paymentmodels.SubscriptionStatusCanceled {
		return s.subscriptionView(ctx, sub), nil
	}
	if scheduledAction(sub) != "" {
		return services.SubscriptionView{}, lockedErr(op)
	}
	switch sub.Status {
	case paymentmodels.SubscriptionStatusActive, paymentmodels.SubscriptionStatusTrialing, paymentmodels.SubscriptionStatusPastDue:
	case paymentmodels.SubscriptionStatusPaused:
		if effectiveFrom != services.EffectiveFromImmediately {
			return services.SubscriptionView{}, invalidErr(op)
		}
	default:
		return services.SubscriptionView{}, lockedErr(op)
	}
	if s.paddle == nil {
		return services.SubscriptionView{}, paddleUnavailableErr(op)
	}
	result, err := s.paddle.CancelSubscription(ctx, sub.Environment, sub.SubscriptionID, effectiveString(effectiveFrom))
	if err != nil {
		return services.SubscriptionView{}, mapPaddleMutationError(op, err)
	}
	merged := mergePaddleSubscription(*sub, result)
	return s.subscriptionView(ctx, &merged), nil
}

func (s *PaymentService) PauseSubscription(ctx context.Context, userID uuid.UUID, opts services.PauseOptions) (services.SubscriptionView, error) {
	const op = "pause subscription"
	if !validEffectiveFrom(opts.EffectiveFrom) || !validOnResume(opts.OnResume) {
		return services.SubscriptionView{}, invalidErr(op)
	}
	sub, err := s.loadCurrentForMutation(ctx, userID, op)
	if err != nil {
		return services.SubscriptionView{}, err
	}
	now := time.Now().UTC()
	if !opts.ResumeAt.IsZero() && !opts.ResumeAt.After(now) {
		return services.SubscriptionView{}, invalidErr(op)
	}
	if opts.OnResume == services.OnResumeContinueExistingBillingPeriod && sub.Status == paymentmodels.SubscriptionStatusPastDue {
		return services.SubscriptionView{}, invalidErr(op)
	}
	if sub.Status == paymentmodels.SubscriptionStatusCanceled {
		return services.SubscriptionView{}, lockedErr(op)
	}
	if sub.Status == paymentmodels.SubscriptionStatusPaused {
		if opts.ResumeAt.IsZero() {
			return s.subscriptionView(ctx, sub), nil
		}
		if sub.ScheduledResumeAt.Valid && sub.ScheduledResumeAt.Time.Equal(opts.ResumeAt) {
			return s.subscriptionView(ctx, sub), nil
		}
		return services.SubscriptionView{}, lockedErr(op)
	}
	switch scheduledAction(sub) {
	case paymentmodels.ScheduledActionPause:
		scheduledResume := time.Time{}
		if sub.ScheduledResumeAt.Valid {
			scheduledResume = sub.ScheduledResumeAt.Time
		}
		if opts.ResumeAt.Equal(scheduledResume) {
			return s.subscriptionView(ctx, sub), nil
		}
		return services.SubscriptionView{}, lockedErr(op)
	case "":
	default:
		return services.SubscriptionView{}, lockedErr(op)
	}
	switch sub.Status {
	case paymentmodels.SubscriptionStatusActive, paymentmodels.SubscriptionStatusTrialing, paymentmodels.SubscriptionStatusPastDue:
	default:
		return services.SubscriptionView{}, lockedErr(op)
	}
	if opts.EffectiveFrom == services.EffectiveFromNextBillingPeriod && !opts.ResumeAt.IsZero() &&
		sub.CurrentPeriodEnd.Valid && !opts.ResumeAt.After(sub.CurrentPeriodEnd.Time) {
		return services.SubscriptionView{}, invalidErr(op)
	}
	if s.paddle == nil {
		return services.SubscriptionView{}, paddleUnavailableErr(op)
	}
	result, err := s.paddle.PauseSubscription(ctx, sub.Environment, sub.SubscriptionID,
		effectiveString(opts.EffectiveFrom), opts.ResumeAt, onResumeString(opts.OnResume))
	if err != nil {
		return services.SubscriptionView{}, mapPaddleMutationError(op, err)
	}
	merged := mergePaddleSubscription(*sub, result)
	return s.subscriptionView(ctx, &merged), nil
}

func (s *PaymentService) ResumeSubscription(ctx context.Context, userID uuid.UUID, opts services.ResumeOptions) (services.SubscriptionView, error) {
	const op = "resume subscription"
	if !validOnResume(opts.OnResume) {
		return services.SubscriptionView{}, invalidErr(op)
	}
	if opts.Immediate && !opts.At.IsZero() {
		return services.SubscriptionView{}, invalidErr(op)
	}
	if !opts.Immediate && opts.At.IsZero() {
		return services.SubscriptionView{}, invalidErr(op)
	}
	now := time.Now().UTC()
	resumePoint := now
	effectiveFrom := paddle.EffectiveImmediately
	if !opts.Immediate {
		if !opts.At.After(now) {
			return services.SubscriptionView{}, invalidErr(op)
		}
		resumePoint = opts.At
		effectiveFrom = opts.At.UTC().Format(time.RFC3339)
	}
	sub, err := s.loadCurrentForMutation(ctx, userID, op)
	if err != nil {
		return services.SubscriptionView{}, err
	}
	if opts.OnResume == services.OnResumeContinueExistingBillingPeriod && sub.CurrentPeriodEnd.Valid &&
		resumePoint.After(sub.CurrentPeriodEnd.Time) {
		return services.SubscriptionView{}, invalidErr(op)
	}
	switch {
	case sub.Status == paymentmodels.SubscriptionStatusPaused:
	case scheduledAction(sub) == paymentmodels.ScheduledActionPause && (sub.Status == paymentmodels.SubscriptionStatusActive || sub.Status == paymentmodels.SubscriptionStatusTrialing || sub.Status == paymentmodels.SubscriptionStatusPastDue):
		if opts.Immediate {
			return services.SubscriptionView{}, invalidErr(op)
		}
	default:
		return services.SubscriptionView{}, lockedErr(op)
	}
	if s.paddle == nil {
		return services.SubscriptionView{}, paddleUnavailableErr(op)
	}
	result, err := s.paddle.ResumeSubscription(ctx, sub.Environment, sub.SubscriptionID,
		effectiveFrom, onResumeString(opts.OnResume))
	if err != nil {
		return services.SubscriptionView{}, mapPaddleMutationError(op, err)
	}
	merged := mergePaddleSubscription(*sub, result)
	return s.subscriptionView(ctx, &merged), nil
}

func (s *PaymentService) RemoveScheduledChange(ctx context.Context, userID uuid.UUID) (services.SubscriptionView, error) {
	const op = "remove scheduled change"
	sub, err := s.loadCurrentForMutation(ctx, userID, op)
	if err != nil {
		return services.SubscriptionView{}, err
	}
	if scheduledAction(sub) == "" {
		return s.subscriptionView(ctx, sub), nil
	}
	if s.paddle == nil {
		return services.SubscriptionView{}, paddleUnavailableErr(op)
	}
	result, err := s.paddle.RemoveScheduledChange(ctx, sub.Environment, sub.SubscriptionID)
	if err != nil {
		return services.SubscriptionView{}, mapPaddleMutationError(op, err)
	}
	merged := mergePaddleSubscription(*sub, result)
	return s.subscriptionView(ctx, &merged), nil
}

func (s *PaymentService) GetUpdatePaymentMethodTransaction(ctx context.Context, userID uuid.UUID) (string, error) {
	const op = "get update payment method transaction"
	sub, err := s.loadCurrentForMutation(ctx, userID, op)
	if err != nil {
		return "", err
	}
	switch sub.Status {
	case paymentmodels.SubscriptionStatusActive, paymentmodels.SubscriptionStatusPastDue:
	default:
		return "", lockedErr(op)
	}
	if s.paddle == nil {
		return "", paddleUnavailableErr(op)
	}
	transactionID, err := s.paddle.GetUpdatePaymentMethodTransaction(ctx, sub.Environment, sub.SubscriptionID)
	if err != nil {
		slog.Warn("services: get update payment method transaction failed", "environment", sub.Environment, "error", err)
		return "", mapPaddleMutationError(op, err)
	}
	return transactionID, nil
}

func (s *PaymentService) loadCurrentForMutation(ctx context.Context, userID uuid.UUID, op string) (*paymentmodels.PaymentSubscription, error) {
	current, err := s.currentSubscription(ctx, userID)
	if err != nil {
		return nil, err
	}
	if current == nil {
		return nil, fmt.Errorf("services: %s: %w", op, models.ErrNotFound)
	}
	return current, nil
}

func mergePaddleSubscription(row paymentmodels.PaymentSubscription, result paddle.Subscription) paymentmodels.PaymentSubscription {
	merged := row
	if result.Status != "" {
		merged.Status = strings.ToLower(strings.TrimSpace(result.Status))
	}
	if result.ScheduledChange != nil {
		action := strings.ToLower(strings.TrimSpace(result.ScheduledChange.Action))
		merged.ScheduledAction = sql.NullString{String: action, Valid: action != ""}
		merged.ScheduledEffectiveAt = nullTimeValue(result.ScheduledChange.EffectiveAt)
		merged.ScheduledResumeAt = nullTimeValue(result.ScheduledChange.ResumeAt)
	} else {
		merged.ScheduledAction = sql.NullString{}
		merged.ScheduledEffectiveAt = sql.NullTime{}
		merged.ScheduledResumeAt = sql.NullTime{}
	}
	if !result.CurrentPeriodStart.IsZero() {
		merged.CurrentPeriodStart = nullTimeValue(result.CurrentPeriodStart)
	}
	if !result.CurrentPeriodEnd.IsZero() {
		merged.CurrentPeriodEnd = nullTimeValue(result.CurrentPeriodEnd)
	}
	merged.NextBilledAt = nullTimeValue(result.NextBilledAt)
	merged.CanceledAt = nullTimeValue(result.CanceledAt)
	merged.PausedAt = nullTimeValue(result.PausedAt)
	switch scheduledAction(&merged) {
	case paymentmodels.ScheduledActionCancel:
		if !merged.CancelRequestedAt.Valid {
			merged.CancelRequestedAt = nullTimeValue(time.Now().UTC())
		}
	default:
		merged.CancelRequestedAt = sql.NullTime{}
	}
	if merged.Status == paymentmodels.SubscriptionStatusCanceled && merged.CanceledAt.Valid && !merged.CancelRequestedAt.Valid {
		merged.CancelRequestedAt = merged.CanceledAt
	}
	return merged
}

func scheduledAction(sub *paymentmodels.PaymentSubscription) string {
	if sub == nil || !sub.ScheduledAction.Valid {
		return ""
	}
	return strings.ToLower(strings.TrimSpace(sub.ScheduledAction.String))
}

func validEffectiveFrom(value services.EffectiveFrom) bool {
	return value == services.EffectiveFromNextBillingPeriod || value == services.EffectiveFromImmediately
}

func validOnResume(value services.OnResume) bool {
	return value == services.OnResumeStartNewBillingPeriod || value == services.OnResumeContinueExistingBillingPeriod
}

func effectiveString(value services.EffectiveFrom) string {
	if value == services.EffectiveFromImmediately {
		return paddle.EffectiveImmediately
	}
	return paddle.EffectiveNextBillingPeriod
}

func onResumeString(value services.OnResume) string {
	if value == services.OnResumeContinueExistingBillingPeriod {
		return paddle.OnResumeContinueExistingBillingPeriod
	}
	return paddle.OnResumeStartNewBillingPeriod
}

func lockedErr(op string) error {
	return fmt.Errorf("services: %s: %w", op, ErrSubscriptionLocked)
}

func invalidErr(op string) error {
	return fmt.Errorf("services: %s: %w", op, services.ErrInvalidInput)
}

func paddleUnavailableErr(op string) error {
	return fmt.Errorf("services: %s: %w", op, models.ErrUnavailable)
}

func mapPaddleMutationError(op string, err error) error {
	switch {
	case errors.Is(err, models.ErrInvalidArgument):
		return fmt.Errorf("services: %s: %w: %w", op, services.ErrInvalidInput, err)
	case errors.Is(err, models.ErrConflict), errors.Is(err, models.ErrNotFound):
		return fmt.Errorf("services: %s: %w: %w", op, ErrSubscriptionLocked, err)
	default:
		return fmt.Errorf("services: %s: %w: %w", op, models.ErrUnavailable, err)
	}
}
