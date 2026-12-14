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
	usersv1 "github.com/kunalPisolkar24/detectAI/services/users/proto/users"
	usersv1connect "github.com/kunalPisolkar24/detectAI/services/users/proto/users/usersv1connect"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type Payment struct {
	payments *paymentsvc.PaymentService
}

var _ usersv1connect.PaymentServiceHandler = (*Payment)(nil)

func NewPayment(payments *paymentsvc.PaymentService) *Payment {
	return &Payment{payments: payments}
}

func (p *Payment) IngestEvent(ctx context.Context, req *connect.Request[usersv1.IngestEventRequest]) (*connect.Response[usersv1.IngestEventResponse], error) {
	if p.payments == nil {
		return nil, apierrors.Unimplemented()
	}
	event, err := paymentEventFrom(req.Msg)
	if err != nil {
		return nil, err
	}
	inserted, err := p.payments.IngestEvent(ctx, event)
	if err != nil {
		return nil, apierrors.ConnectError(err)
	}
	return connect.NewResponse(&usersv1.IngestEventResponse{Inserted: inserted}), nil
}

func (p *Payment) ProcessBatch(ctx context.Context, req *connect.Request[usersv1.ProcessBatchRequest]) (*connect.Response[usersv1.ProcessBatchResponse], error) {
	if p.payments == nil {
		return nil, apierrors.Unimplemented()
	}
	result, err := p.payments.ProcessBatch(ctx,
		int(req.Msg.GetBatchLimit()),
		req.Msg.GetLease().AsDuration(),
	)
	if err != nil {
		return nil, apierrors.ConnectError(err)
	}
	return connect.NewResponse(&usersv1.ProcessBatchResponse{
		Applied:  int32(result.Applied),
		Stale:    int32(result.Stale),
		Ignored:  int32(result.Ignored),
		Retried:  int32(result.Retried),
		Orphaned: int32(result.Orphaned),
	}), nil
}

func (p *Payment) Sweep(ctx context.Context, req *connect.Request[usersv1.PaymentSweepRequest]) (*connect.Response[usersv1.PaymentSweepResponse], error) {
	if p.payments == nil {
		return nil, apierrors.Unimplemented()
	}
	environment := req.Msg.GetEnvironment()
	if !validEnvironment(environment) || req.Msg.GetSweepTime() == nil {
		return nil, invalidPaymentArgument()
	}
	canceled, err := p.payments.Sweep(ctx, environment,
		int(req.Msg.GetBatchLimit()),
		req.Msg.GetSweepTime().AsTime(),
	)
	if err != nil {
		return nil, apierrors.ConnectError(err)
	}
	return connect.NewResponse(&usersv1.PaymentSweepResponse{Canceled: int32(canceled)}), nil
}

func (p *Payment) Cleanup(ctx context.Context, req *connect.Request[usersv1.PaymentCleanupRequest]) (*connect.Response[usersv1.PaymentCleanupResponse], error) {
	if p.payments == nil {
		return nil, apierrors.Unimplemented()
	}
	deleted, err := p.payments.Cleanup(ctx,
		req.Msg.GetOlderThan().AsDuration(),
		int(req.Msg.GetBatchLimit()),
	)
	if err != nil {
		return nil, apierrors.ConnectError(err)
	}
	return connect.NewResponse(&usersv1.PaymentCleanupResponse{Deleted: int32(deleted)}), nil
}

func (p *Payment) GetSubscription(ctx context.Context, req *connect.Request[usersv1.GetSubscriptionRequest]) (*connect.Response[usersv1.GetSubscriptionResponse], error) {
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
	return connect.NewResponse(&usersv1.GetSubscriptionResponse{Subscription: subscriptionProto(view)}), nil
}

func (p *Payment) ListTransactions(ctx context.Context, req *connect.Request[usersv1.ListTransactionsRequest]) (*connect.Response[usersv1.ListTransactionsResponse], error) {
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
	items := make([]*usersv1.PaymentTransaction, 0, len(rows))
	for _, row := range rows {
		items = append(items, transactionProto(row))
	}
	return connect.NewResponse(&usersv1.ListTransactionsResponse{
		Transactions: items,
		TotalCount:   total,
		Offset:       int32(offset),
		PageSize:     int32(pageSize),
	}), nil
}

func (p *Payment) ListPaymentMethods(ctx context.Context, req *connect.Request[usersv1.ListPaymentMethodsRequest]) (*connect.Response[usersv1.ListPaymentMethodsResponse], error) {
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
	items := make([]*usersv1.PaymentMethod, 0, len(methods))
	for _, method := range methods {
		items = append(items, paymentMethodProto(method))
	}
	return connect.NewResponse(&usersv1.ListPaymentMethodsResponse{PaymentMethods: items}), nil
}

func (p *Payment) GetTransactionInvoiceURL(ctx context.Context, req *connect.Request[usersv1.GetTransactionInvoiceURLRequest]) (*connect.Response[usersv1.GetTransactionInvoiceURLResponse], error) {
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
	return connect.NewResponse(&usersv1.GetTransactionInvoiceURLResponse{
		Url:       invoice.URL,
		ExpiresAt: timestamppb.New(invoice.ExpiresAt),
	}), nil
}

func (p *Payment) CancelSubscription(ctx context.Context, req *connect.Request[usersv1.CancelSubscriptionRequest]) (*connect.Response[usersv1.CancelSubscriptionResponse], error) {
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
	return connect.NewResponse(&usersv1.CancelSubscriptionResponse{Subscription: subscriptionProto(view)}), nil
}

func (p *Payment) PauseSubscription(ctx context.Context, req *connect.Request[usersv1.PauseSubscriptionRequest]) (*connect.Response[usersv1.PauseSubscriptionResponse], error) {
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
	return connect.NewResponse(&usersv1.PauseSubscriptionResponse{Subscription: subscriptionProto(view)}), nil
}

func (p *Payment) ResumeSubscription(ctx context.Context, req *connect.Request[usersv1.ResumeSubscriptionRequest]) (*connect.Response[usersv1.ResumeSubscriptionResponse], error) {
	if p.payments == nil {
		return nil, apierrors.Unimplemented()
	}
	onResume, err := onResumeProto(req.Msg.GetOnResume())
	if err != nil {
		return nil, err
	}
	opts := paymentsvc.ResumeOptions{OnResume: onResume}
	switch effectiveFrom := req.Msg.GetEffectiveFrom().(type) {
	case *usersv1.ResumeSubscriptionRequest_Immediately:
		opts.Immediate = true
	case *usersv1.ResumeSubscriptionRequest_At:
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
	return connect.NewResponse(&usersv1.ResumeSubscriptionResponse{Subscription: subscriptionProto(view)}), nil
}

func (p *Payment) RemoveScheduledChange(ctx context.Context, req *connect.Request[usersv1.RemoveScheduledChangeRequest]) (*connect.Response[usersv1.RemoveScheduledChangeResponse], error) {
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
	return connect.NewResponse(&usersv1.RemoveScheduledChangeResponse{Subscription: subscriptionProto(view)}), nil
}

func effectiveFromProto(value usersv1.SubscriptionEffectiveFrom) (paymentsvc.EffectiveFrom, error) {
	switch value {
	case usersv1.SubscriptionEffectiveFrom_SUBSCRIPTION_EFFECTIVE_FROM_UNSPECIFIED,
		usersv1.SubscriptionEffectiveFrom_SUBSCRIPTION_EFFECTIVE_FROM_NEXT_BILLING_PERIOD:
		return paymentsvc.EffectiveFromNextBillingPeriod, nil
	case usersv1.SubscriptionEffectiveFrom_SUBSCRIPTION_EFFECTIVE_FROM_IMMEDIATELY:
		return paymentsvc.EffectiveFromImmediately, nil
	default:
		return paymentsvc.EffectiveFromNextBillingPeriod, invalidPaymentArgument()
	}
}

func onResumeProto(value usersv1.OnResume) (paymentsvc.OnResume, error) {
	switch value {
	case usersv1.OnResume_ON_RESUME_UNSPECIFIED,
		usersv1.OnResume_ON_RESUME_START_NEW_BILLING_PERIOD:
		return paymentsvc.OnResumeStartNewBillingPeriod, nil
	case usersv1.OnResume_ON_RESUME_CONTINUE_EXISTING_BILLING_PERIOD:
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

func paymentEventFrom(msg *usersv1.IngestEventRequest) (paymentmodels.PaymentEvent, error) {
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
