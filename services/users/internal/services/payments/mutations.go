package payments

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/kunalPisolkar24/detectAI/services/users/internal/models"
	paymentmodels "github.com/kunalPisolkar24/detectAI/services/users/internal/models/payments"
	"github.com/kunalPisolkar24/detectAI/services/users/internal/platform/client/paddle"
	"github.com/kunalPisolkar24/detectAI/services/users/internal/services"
)

var ErrSubscriptionLocked = errors.New("payments: subscription state does not allow this operation")

type EffectiveFrom int

const (
	EffectiveFromNextBillingPeriod EffectiveFrom = iota
	EffectiveFromImmediately
)

type OnResume int

const (
	OnResumeStartNewBillingPeriod OnResume = iota
	OnResumeContinueExistingBillingPeriod
)

type PauseOptions struct {
	EffectiveFrom EffectiveFrom
	ResumeAt      time.Time
	OnResume      OnResume
}

type ResumeOptions struct {
	Immediate bool
	At        time.Time
	OnResume  OnResume
}

func (s *PaymentService) CancelSubscription(ctx context.Context, userID uuid.UUID, effectiveFrom EffectiveFrom) (SubscriptionView, error) {
	const op = "cancel subscription"
	if !validEffectiveFrom(effectiveFrom) {
		return SubscriptionView{}, invalidErr(op)
	}
	sub, err := s.loadCurrentForMutation(ctx, userID, op)
	if err != nil {
		return SubscriptionView{}, err
	}
	if sub.Status == "canceled" {
		return s.subscriptionView(ctx, sub), nil
	}
	if scheduledAction(sub) != "" {
		return SubscriptionView{}, lockedErr(op)
	}
	switch sub.Status {
	case "active", "trialing", "past_due":
	case "paused":
		if effectiveFrom != EffectiveFromImmediately {
			return SubscriptionView{}, invalidErr(op)
		}
	default:
		return SubscriptionView{}, lockedErr(op)
	}
	if s.paddle == nil {
		return SubscriptionView{}, paddleUnavailableErr(op)
	}
	result, err := s.paddle.CancelSubscription(ctx, sub.Environment, sub.SubscriptionID, effectiveString(effectiveFrom))
	if err != nil {
		return SubscriptionView{}, mapPaddleMutationError(op, err)
	}
	merged := mergePaddleSubscription(*sub, result)
	return s.subscriptionView(ctx, &merged), nil
}

func (s *PaymentService) PauseSubscription(ctx context.Context, userID uuid.UUID, opts PauseOptions) (SubscriptionView, error) {
	const op = "pause subscription"
	if !validEffectiveFrom(opts.EffectiveFrom) || !validOnResume(opts.OnResume) {
		return SubscriptionView{}, invalidErr(op)
	}
	sub, err := s.loadCurrentForMutation(ctx, userID, op)
	if err != nil {
		return SubscriptionView{}, err
	}
	now := time.Now().UTC()
	if !opts.ResumeAt.IsZero() && !opts.ResumeAt.After(now) {
		return SubscriptionView{}, invalidErr(op)
	}
	if opts.OnResume == OnResumeContinueExistingBillingPeriod && sub.Status == "past_due" {
		return SubscriptionView{}, invalidErr(op)
	}
	if sub.Status == "canceled" {
		return SubscriptionView{}, lockedErr(op)
	}
	if sub.Status == "paused" {
		if opts.ResumeAt.IsZero() {
			return s.subscriptionView(ctx, sub), nil
		}
		if sub.ScheduledResumeAt.Valid && sub.ScheduledResumeAt.Time.Equal(opts.ResumeAt) {
			return s.subscriptionView(ctx, sub), nil
		}
		return SubscriptionView{}, lockedErr(op)
	}
	switch scheduledAction(sub) {
	case "pause":
		scheduledResume := time.Time{}
		if sub.ScheduledResumeAt.Valid {
			scheduledResume = sub.ScheduledResumeAt.Time
		}
		if opts.ResumeAt.Equal(scheduledResume) {
			return s.subscriptionView(ctx, sub), nil
		}
		return SubscriptionView{}, lockedErr(op)
	case "":
	default:
		return SubscriptionView{}, lockedErr(op)
	}
	switch sub.Status {
	case "active", "trialing", "past_due":
	default:
		return SubscriptionView{}, lockedErr(op)
	}
	if opts.EffectiveFrom == EffectiveFromNextBillingPeriod && !opts.ResumeAt.IsZero() &&
		sub.CurrentPeriodEnd.Valid && !opts.ResumeAt.After(sub.CurrentPeriodEnd.Time) {
		return SubscriptionView{}, invalidErr(op)
	}
	if s.paddle == nil {
		return SubscriptionView{}, paddleUnavailableErr(op)
	}
	result, err := s.paddle.PauseSubscription(ctx, sub.Environment, sub.SubscriptionID,
		effectiveString(opts.EffectiveFrom), opts.ResumeAt, onResumeString(opts.OnResume))
	if err != nil {
		return SubscriptionView{}, mapPaddleMutationError(op, err)
	}
	merged := mergePaddleSubscription(*sub, result)
	return s.subscriptionView(ctx, &merged), nil
}

func (s *PaymentService) ResumeSubscription(ctx context.Context, userID uuid.UUID, opts ResumeOptions) (SubscriptionView, error) {
	const op = "resume subscription"
	if !validOnResume(opts.OnResume) {
		return SubscriptionView{}, invalidErr(op)
	}
	if opts.Immediate && !opts.At.IsZero() {
		return SubscriptionView{}, invalidErr(op)
	}
	if !opts.Immediate && opts.At.IsZero() {
		return SubscriptionView{}, invalidErr(op)
	}
	now := time.Now().UTC()
	resumePoint := now
	effectiveFrom := paddle.EffectiveImmediately
	if !opts.Immediate {
		if !opts.At.After(now) {
			return SubscriptionView{}, invalidErr(op)
		}
		resumePoint = opts.At
		effectiveFrom = opts.At.UTC().Format(time.RFC3339)
	}
	sub, err := s.loadCurrentForMutation(ctx, userID, op)
	if err != nil {
		return SubscriptionView{}, err
	}
	if opts.OnResume == OnResumeContinueExistingBillingPeriod && sub.CurrentPeriodEnd.Valid &&
		resumePoint.After(sub.CurrentPeriodEnd.Time) {
		return SubscriptionView{}, invalidErr(op)
	}
	switch {
	case sub.Status == "paused":
	case scheduledAction(sub) == "pause" && (sub.Status == "active" || sub.Status == "trialing" || sub.Status == "past_due"):
		if opts.Immediate {
			return SubscriptionView{}, invalidErr(op)
		}
	default:
		return SubscriptionView{}, lockedErr(op)
	}
	if s.paddle == nil {
		return SubscriptionView{}, paddleUnavailableErr(op)
	}
	result, err := s.paddle.ResumeSubscription(ctx, sub.Environment, sub.SubscriptionID,
		effectiveFrom, onResumeString(opts.OnResume))
	if err != nil {
		return SubscriptionView{}, mapPaddleMutationError(op, err)
	}
	merged := mergePaddleSubscription(*sub, result)
	return s.subscriptionView(ctx, &merged), nil
}

func (s *PaymentService) RemoveScheduledChange(ctx context.Context, userID uuid.UUID) (SubscriptionView, error) {
	const op = "remove scheduled change"
	sub, err := s.loadCurrentForMutation(ctx, userID, op)
	if err != nil {
		return SubscriptionView{}, err
	}
	if scheduledAction(sub) == "" {
		return s.subscriptionView(ctx, sub), nil
	}
	if s.paddle == nil {
		return SubscriptionView{}, paddleUnavailableErr(op)
	}
	result, err := s.paddle.RemoveScheduledChange(ctx, sub.Environment, sub.SubscriptionID)
	if err != nil {
		return SubscriptionView{}, mapPaddleMutationError(op, err)
	}
	merged := mergePaddleSubscription(*sub, result)
	return s.subscriptionView(ctx, &merged), nil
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
	case "cancel":
		if !merged.CancelRequestedAt.Valid {
			merged.CancelRequestedAt = nullTimeValue(time.Now().UTC())
		}
	default:
		merged.CancelRequestedAt = sql.NullTime{}
	}
	if merged.Status == "canceled" && merged.CanceledAt.Valid && !merged.CancelRequestedAt.Valid {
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

func validEffectiveFrom(value EffectiveFrom) bool {
	return value == EffectiveFromNextBillingPeriod || value == EffectiveFromImmediately
}

func validOnResume(value OnResume) bool {
	return value == OnResumeStartNewBillingPeriod || value == OnResumeContinueExistingBillingPeriod
}

func effectiveString(value EffectiveFrom) string {
	if value == EffectiveFromImmediately {
		return paddle.EffectiveImmediately
	}
	return paddle.EffectiveNextBillingPeriod
}

func onResumeString(value OnResume) string {
	if value == OnResumeContinueExistingBillingPeriod {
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
