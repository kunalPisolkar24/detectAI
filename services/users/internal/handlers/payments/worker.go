package payments

import (
	"context"

	"connectrpc.com/connect"

	"github.com/kunalPisolkar24/detectAI/services/users/internal/handlers/apierrors"
	paymentsvc "github.com/kunalPisolkar24/detectAI/services/users/internal/services/payments"
	paymentsv1 "github.com/kunalPisolkar24/detectAI/services/users/proto/users/payments"
	paymentsconnect "github.com/kunalPisolkar24/detectAI/services/users/proto/users/payments/usersv1connect"
)

type Worker struct {
	payments *paymentsvc.PaymentService
}

var _ paymentsconnect.PaymentWorkerServiceHandler = (*Worker)(nil)

func NewWorker(payments *paymentsvc.PaymentService) *Worker {
	return &Worker{payments: payments}
}

func (w *Worker) IngestEvent(ctx context.Context, req *connect.Request[paymentsv1.IngestEventRequest]) (*connect.Response[paymentsv1.IngestEventResponse], error) {
	if w.payments == nil {
		return nil, apierrors.Unimplemented()
	}
	event, err := paymentEventFrom(req.Msg)
	if err != nil {
		return nil, err
	}
	inserted, err := w.payments.IngestEvent(ctx, event)
	if err != nil {
		return nil, apierrors.ConnectError(err)
	}
	return connect.NewResponse(&paymentsv1.IngestEventResponse{Inserted: inserted}), nil
}

func (w *Worker) ProcessBatch(ctx context.Context, req *connect.Request[paymentsv1.ProcessBatchRequest]) (*connect.Response[paymentsv1.ProcessBatchResponse], error) {
	if w.payments == nil {
		return nil, apierrors.Unimplemented()
	}
	result, err := w.payments.ProcessBatch(ctx,
		int(req.Msg.GetBatchLimit()),
		req.Msg.GetLease().AsDuration(),
	)
	if err != nil {
		return nil, apierrors.ConnectError(err)
	}
	return connect.NewResponse(&paymentsv1.ProcessBatchResponse{
		Applied:  int32(result.Applied),
		Stale:    int32(result.Stale),
		Ignored:  int32(result.Ignored),
		Retried:  int32(result.Retried),
		Orphaned: int32(result.Orphaned),
	}), nil
}

func (w *Worker) Sweep(ctx context.Context, req *connect.Request[paymentsv1.PaymentSweepRequest]) (*connect.Response[paymentsv1.PaymentSweepResponse], error) {
	if w.payments == nil {
		return nil, apierrors.Unimplemented()
	}
	environment := req.Msg.GetEnvironment()
	if !validEnvironment(environment) || req.Msg.GetSweepTime() == nil {
		return nil, invalidPaymentArgument()
	}
	canceled, err := w.payments.Sweep(ctx, environment,
		int(req.Msg.GetBatchLimit()),
		req.Msg.GetSweepTime().AsTime(),
	)
	if err != nil {
		return nil, apierrors.ConnectError(err)
	}
	return connect.NewResponse(&paymentsv1.PaymentSweepResponse{Canceled: int32(canceled)}), nil
}

func (w *Worker) Cleanup(ctx context.Context, req *connect.Request[paymentsv1.PaymentCleanupRequest]) (*connect.Response[paymentsv1.PaymentCleanupResponse], error) {
	if w.payments == nil {
		return nil, apierrors.Unimplemented()
	}
	deleted, err := w.payments.Cleanup(ctx,
		req.Msg.GetOlderThan().AsDuration(),
		int(req.Msg.GetBatchLimit()),
	)
	if err != nil {
		return nil, apierrors.ConnectError(err)
	}
	return connect.NewResponse(&paymentsv1.PaymentCleanupResponse{Deleted: int32(deleted)}), nil
}
