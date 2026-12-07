package payments

import (
	"context"
	"database/sql"
	"errors"
	"github.com/kunalPisolkar24/detectAI/services/users/internal/handlers/apierrors"

	"connectrpc.com/connect"
	"github.com/google/uuid"

	paymentmodels "github.com/kunalPisolkar24/detectAI/services/users/internal/models/payments"
	paymentsvc "github.com/kunalPisolkar24/detectAI/services/users/internal/services/payments"
	usersv1 "github.com/kunalPisolkar24/detectAI/services/users/proto/users"
	usersv1connect "github.com/kunalPisolkar24/detectAI/services/users/proto/users/usersv1connect"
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
