package payments

import (
	"context"
	"database/sql"
	"errors"
	"github.com/kunalPisolkar24/detectAI/services/users/internal/handlers/apierrors"

	"connectrpc.com/connect"
	"github.com/google/uuid"

	authintercept "github.com/kunalPisolkar24/detectAI/services/users/internal/handlers/interceptors/auth"
	paymentmodels "github.com/kunalPisolkar24/detectAI/services/users/internal/models/payments"
	paymentsvc "github.com/kunalPisolkar24/detectAI/services/users/internal/services/payments"
	paymentsv1 "github.com/kunalPisolkar24/detectAI/services/users/proto/users/payments"
	paymentsconnect "github.com/kunalPisolkar24/detectAI/services/users/proto/users/payments/usersv1connect"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type Payment struct {
	payments *paymentsvc.PaymentService
}

var _ paymentsconnect.PaymentServiceHandler = (*Payment)(nil)

func NewPayment(payments *paymentsvc.PaymentService) *Payment {
	return &Payment{payments: payments}
}

func (p *Payment) GetSubscription(ctx context.Context, req *connect.Request[paymentsv1.GetSubscriptionRequest]) (*connect.Response[paymentsv1.GetSubscriptionResponse], error) {
	if p.payments == nil {
		return nil, apierrors.Unimplemented()
	}
	userID, err := userIDFrom(ctx)
	if err != nil {
		return nil, err
	}
	view, err := p.payments.GetSubscription(ctx, userID)
	if err != nil {
		return nil, apierrors.ConnectError(err)
	}
	return connect.NewResponse(&paymentsv1.GetSubscriptionResponse{Subscription: subscriptionProto(view)}), nil
}

func (p *Payment) ListTransactions(ctx context.Context, req *connect.Request[paymentsv1.ListTransactionsRequest]) (*connect.Response[paymentsv1.ListTransactionsResponse], error) {
	if p.payments == nil {
		return nil, apierrors.Unimplemented()
	}
	userID, err := userIDFrom(ctx)
	if err != nil {
		return nil, err
	}
	filter := paymentmodels.TransactionFilter{
		Environment:     req.Msg.GetEnvironment(),
		Statuses:        req.Msg.GetStatuses(),
		InvoiceContains: req.Msg.GetInvoiceContains(),
		Offset:          int(req.Msg.GetOffset()),
		Limit:           int(req.Msg.GetPageSize()),
	}
	if req.Msg.GetBilledFrom() != nil {
		filter.BilledFrom = sql.NullTime{Time: req.Msg.GetBilledFrom().AsTime(), Valid: true}
	}
	if req.Msg.GetBilledTo() != nil {
		filter.BilledTo = sql.NullTime{Time: req.Msg.GetBilledTo().AsTime(), Valid: true}
	}
	rows, total, offset, pageSize, err := p.payments.ListTransactions(ctx, userID, filter)
	if err != nil {
		return nil, apierrors.ConnectError(err)
	}
	items := make([]*paymentsv1.PaymentTransaction, 0, len(rows))
	for _, row := range rows {
		items = append(items, transactionProto(row))
	}
	return connect.NewResponse(&paymentsv1.ListTransactionsResponse{
		Transactions: items,
		TotalCount:   total,
		Offset:       int32(offset),
		PageSize:     int32(pageSize),
	}), nil
}

func (p *Payment) ListPaymentMethods(ctx context.Context, req *connect.Request[paymentsv1.ListPaymentMethodsRequest]) (*connect.Response[paymentsv1.ListPaymentMethodsResponse], error) {
	if p.payments == nil {
		return nil, apierrors.Unimplemented()
	}
	userID, err := userIDFrom(ctx)
	if err != nil {
		return nil, err
	}
	methods, err := p.payments.ListPaymentMethods(ctx, userID, req.Msg.GetEnvironment())
	if err != nil {
		return nil, apierrors.ConnectError(err)
	}
	items := make([]*paymentsv1.PaymentMethod, 0, len(methods))
	for _, method := range methods {
		items = append(items, paymentMethodProto(method))
	}
	return connect.NewResponse(&paymentsv1.ListPaymentMethodsResponse{PaymentMethods: items}), nil
}

func (p *Payment) GetTransactionInvoiceURL(ctx context.Context, req *connect.Request[paymentsv1.GetTransactionInvoiceURLRequest]) (*connect.Response[paymentsv1.GetTransactionInvoiceURLResponse], error) {
	if p.payments == nil {
		return nil, apierrors.Unimplemented()
	}
	userID, err := userIDFrom(ctx)
	if err != nil {
		return nil, err
	}
	invoice, err := p.payments.GetInvoiceURL(ctx, userID, req.Msg.GetTransactionId(), req.Msg.GetEnvironment())
	if err != nil {
		if errors.Is(err, paymentsvc.ErrInvoiceUnavailable) {
			return nil, connect.NewError(connect.CodeFailedPrecondition, errors.New("invoice unavailable"))
		}
		return nil, apierrors.ConnectError(err)
	}
	return connect.NewResponse(&paymentsv1.GetTransactionInvoiceURLResponse{
		Url:       invoice.URL,
		ExpiresAt: timestamppb.New(invoice.ExpiresAt),
	}), nil
}

func (p *Payment) CancelSubscription(ctx context.Context, req *connect.Request[paymentsv1.CancelSubscriptionRequest]) (*connect.Response[paymentsv1.CancelSubscriptionResponse], error) {
	if p.payments == nil {
		return nil, apierrors.Unimplemented()
	}
	effectiveFrom, err := effectiveFromProto(req.Msg.GetEffectiveFrom())
	if err != nil {
		return nil, err
	}
	userID, err := userIDFrom(ctx)
	if err != nil {
		return nil, err
	}
	view, err := p.payments.CancelSubscription(ctx, userID, effectiveFrom)
	if err != nil {
		return nil, mutationError(err)
	}
	return connect.NewResponse(&paymentsv1.CancelSubscriptionResponse{Subscription: subscriptionProto(view)}), nil
}

func (p *Payment) PauseSubscription(ctx context.Context, req *connect.Request[paymentsv1.PauseSubscriptionRequest]) (*connect.Response[paymentsv1.PauseSubscriptionResponse], error) {
	if p.payments == nil {
		return nil, apierrors.Unimplemented()
	}
	effectiveFrom, err := effectiveFromProto(req.Msg.GetEffectiveFrom())
	if err != nil {
		return nil, err
	}
	onResume, err := onResumeProto(req.Msg.GetOnResume())
	if err != nil {
		return nil, err
	}
	opts := paymentsvc.PauseOptions{EffectiveFrom: effectiveFrom, OnResume: onResume}
	if req.Msg.GetResumeAt() != nil {
		opts.ResumeAt = req.Msg.GetResumeAt().AsTime()
	}
	userID, err := userIDFrom(ctx)
	if err != nil {
		return nil, err
	}
	view, err := p.payments.PauseSubscription(ctx, userID, opts)
	if err != nil {
		return nil, mutationError(err)
	}
	return connect.NewResponse(&paymentsv1.PauseSubscriptionResponse{Subscription: subscriptionProto(view)}), nil
}

func (p *Payment) ResumeSubscription(ctx context.Context, req *connect.Request[paymentsv1.ResumeSubscriptionRequest]) (*connect.Response[paymentsv1.ResumeSubscriptionResponse], error) {
	if p.payments == nil {
		return nil, apierrors.Unimplemented()
	}
	onResume, err := onResumeProto(req.Msg.GetOnResume())
	if err != nil {
		return nil, err
	}
	opts := paymentsvc.ResumeOptions{OnResume: onResume}
	switch effectiveFrom := req.Msg.GetEffectiveFrom().(type) {
	case *paymentsv1.ResumeSubscriptionRequest_Immediately:
		opts.Immediate = true
	case *paymentsv1.ResumeSubscriptionRequest_At:
		if effectiveFrom.At == nil {
			return nil, invalidPaymentArgument()
		}
		opts.At = effectiveFrom.At.AsTime()
	default:
		return nil, invalidPaymentArgument()
	}
	userID, err := userIDFrom(ctx)
	if err != nil {
		return nil, err
	}
	view, err := p.payments.ResumeSubscription(ctx, userID, opts)
	if err != nil {
		return nil, mutationError(err)
	}
	return connect.NewResponse(&paymentsv1.ResumeSubscriptionResponse{Subscription: subscriptionProto(view)}), nil
}

func (p *Payment) RemoveScheduledChange(ctx context.Context, req *connect.Request[paymentsv1.RemoveScheduledChangeRequest]) (*connect.Response[paymentsv1.RemoveScheduledChangeResponse], error) {
	if p.payments == nil {
		return nil, apierrors.Unimplemented()
	}
	userID, err := userIDFrom(ctx)
	if err != nil {
		return nil, err
	}
	view, err := p.payments.RemoveScheduledChange(ctx, userID)
	if err != nil {
		return nil, mutationError(err)
	}
	return connect.NewResponse(&paymentsv1.RemoveScheduledChangeResponse{Subscription: subscriptionProto(view)}), nil
}

func effectiveFromProto(value paymentsv1.SubscriptionEffectiveFrom) (paymentsvc.EffectiveFrom, error) {
	switch value {
	case paymentsv1.SubscriptionEffectiveFrom_SUBSCRIPTION_EFFECTIVE_FROM_UNSPECIFIED,
		paymentsv1.SubscriptionEffectiveFrom_SUBSCRIPTION_EFFECTIVE_FROM_NEXT_BILLING_PERIOD:
		return paymentsvc.EffectiveFromNextBillingPeriod, nil
	case paymentsv1.SubscriptionEffectiveFrom_SUBSCRIPTION_EFFECTIVE_FROM_IMMEDIATELY:
		return paymentsvc.EffectiveFromImmediately, nil
	default:
		return paymentsvc.EffectiveFromNextBillingPeriod, invalidPaymentArgument()
	}
}

func onResumeProto(value paymentsv1.OnResume) (paymentsvc.OnResume, error) {
	switch value {
	case paymentsv1.OnResume_ON_RESUME_UNSPECIFIED,
		paymentsv1.OnResume_ON_RESUME_START_NEW_BILLING_PERIOD:
		return paymentsvc.OnResumeStartNewBillingPeriod, nil
	case paymentsv1.OnResume_ON_RESUME_CONTINUE_EXISTING_BILLING_PERIOD:
		return paymentsvc.OnResumeContinueExistingBillingPeriod, nil
	default:
		return paymentsvc.OnResumeStartNewBillingPeriod, invalidPaymentArgument()
	}
}

func mutationError(err error) error {
	if errors.Is(err, paymentsvc.ErrSubscriptionLocked) {
		return connect.NewError(connect.CodeFailedPrecondition, errors.New("subscription operation not allowed"))
	}
	return apierrors.ConnectError(err)
}

func userIDFrom(ctx context.Context) (uuid.UUID, error) {
	userID, ok := authintercept.UserIDFrom(ctx)
	if !ok {
		return uuid.UUID{}, apierrors.Unauthenticated()
	}
	return userID, nil
}

func paymentEventFrom(msg *paymentsv1.IngestEventRequest) (paymentmodels.PaymentEvent, error) {
	var event paymentmodels.PaymentEvent
	if msg.GetEventId() == "" || msg.GetEventType() == "" || !validEnvironment(msg.GetEnvironment()) ||
		msg.GetOccurredAt() == nil || len(msg.GetPayload()) == 0 {
		return event, invalidPaymentArgument()
	}
	var userID *uuid.UUID
	if msg.GetUserId() != "" {
		parsed, err := uuid.Parse(msg.GetUserId())
		if err != nil {
			return event, invalidPaymentArgument()
		}
		userID = &parsed
	}
	return paymentmodels.PaymentEvent{
		EventID:        msg.GetEventId(),
		Environment:    msg.GetEnvironment(),
		EventType:      msg.GetEventType(),
		OccurredAt:     msg.GetOccurredAt().AsTime(),
		NotificationID: nullableString(msg.GetNotificationId()),
		Source:         msg.GetSource(),
		UserID:         userID,
		CustomerID:     nullableString(msg.GetCustomerId()),
		SubscriptionID: nullableString(msg.GetSubscriptionId()),
		TransactionID:  nullableString(msg.GetTransactionId()),
		Payload:        msg.GetPayload(),
	}, nil
}

func nullableString(value string) sql.NullString {
	return sql.NullString{String: value, Valid: value != ""}
}

func validEnvironment(environment string) bool {
	return environment == "sandbox" || environment == "production"
}

func invalidPaymentArgument() error {
	return connect.NewError(connect.CodeInvalidArgument, errors.New("invalid payment request"))
}
