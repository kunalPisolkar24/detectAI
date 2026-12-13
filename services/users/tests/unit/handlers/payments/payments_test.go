package payments_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/google/uuid"
	"google.golang.org/protobuf/types/known/durationpb"
	"google.golang.org/protobuf/types/known/timestamppb"

	paymenthandlers "github.com/kunalPisolkar24/detectAI/services/users/internal/handlers/payments"
	paymentmodels "github.com/kunalPisolkar24/detectAI/services/users/internal/models/payments"
	"github.com/kunalPisolkar24/detectAI/services/users/internal/platform/observability"
	"github.com/kunalPisolkar24/detectAI/services/users/internal/repository"
	paymentsvc "github.com/kunalPisolkar24/detectAI/services/users/internal/services/payments"
	usersv1 "github.com/kunalPisolkar24/detectAI/services/users/proto/users"
)

type fakeEvents struct {
	repository.PaymentEventRepository
	created     []paymentmodels.PaymentEvent
	cleanupHits int
	createErr   error
	claimErr    error
	cleanupErr  error
}

func (f *fakeEvents) CreatePaymentEvent(_ context.Context, event paymentmodels.PaymentEvent) (bool, error) {
	if f.createErr != nil {
		return false, f.createErr
	}
	f.created = append(f.created, event)
	return true, nil
}

func (f *fakeEvents) ClaimPaymentEvents(context.Context, int, time.Duration) ([]paymentmodels.PaymentEvent, error) {
	if f.claimErr != nil {
		return nil, f.claimErr
	}
	return nil, nil
}

func (f *fakeEvents) CleanupPaymentEvents(_ context.Context, _ time.Duration, _ int) (int, error) {
	if f.cleanupErr != nil {
		return 0, f.cleanupErr
	}
	f.cleanupHits++
	return 3, nil
}

type fakeSubscriptions struct {
	repository.PaymentSubscriptionRepository
	listErr error
}

func (f fakeSubscriptions) ListDuePaymentSubscriptions(context.Context, string, time.Time, int) ([]paymentmodels.PaymentSubscription, error) {
	if f.listErr != nil {
		return nil, f.listErr
	}
	return nil, nil
}

type fakeTx struct {
	repos repository.Repositories
}

func (f fakeTx) WithTx(_ context.Context, fn func(repository.Repositories) error) error {
	return fn(f.repos)
}

type fakeInvalidator struct{}

func (fakeInvalidator) Invalidate(context.Context, uuid.UUID) error { return nil }

func newHandler(events *fakeEvents) *paymenthandlers.Payment {
	return newHandlerWith(events, fakeSubscriptions{})
}

func newHandlerWith(events *fakeEvents, subs fakeSubscriptions) *paymenthandlers.Payment {
	tx := fakeTx{repos: repository.Repositories{Events: events, Subscriptions: subs}}
	return paymenthandlers.NewPayment(paymentsvc.NewPaymentService(tx, events, subs, nil, nil, nil, nil, fakeInvalidator{}, nil, observability.NullTelemetry{}, "production"))
}

func TestIngestEventMapping(t *testing.T) {
	events := &fakeEvents{}
	handler := newHandler(events)
	ctx := context.Background()
	userID := uuid.New()
	occurred := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)

	req := connect.NewRequest(&usersv1.IngestEventRequest{
		EventId: "evt-1", Environment: "production", EventType: "subscription.created",
		OccurredAt: timestamppb.New(occurred), UserId: userID.String(),
		CustomerId: "ctm_1", SubscriptionId: "sub_1", TransactionId: "txn_1",
		Payload: []byte(`{"data":{"id":"sub_1","status":"active","customer_id":"ctm_1"}}`),
	})
	resp, err := handler.IngestEvent(ctx, req)
	if err != nil || !resp.Msg.GetInserted() {
		t.Fatalf("IngestEvent = (%+v, %v)", resp.Msg, err)
	}
	if len(events.created) != 1 {
		t.Fatalf("created events = %d, want 1", len(events.created))
	}
	stored := events.created[0]
	if stored.CustomerID.String != "ctm_1" || stored.SubscriptionID.String != "sub_1" || stored.TransactionID.String != "txn_1" {
		t.Fatalf("stored event ids = %+v", stored)
	}
	if stored.UserID == nil || *stored.UserID != userID {
		t.Fatalf("stored user id = %+v, want %v", stored.UserID, userID)
	}
}

func TestIngestEventValidation(t *testing.T) {
	handler := newHandler(&fakeEvents{})
	ctx := context.Background()

	cases := []*usersv1.IngestEventRequest{
		{EventType: "ping", Environment: "production", OccurredAt: timestamppb.Now(), Payload: []byte(`{}`)},
		{EventId: "e1", Environment: "production", OccurredAt: timestamppb.Now(), Payload: []byte(`{}`)},
		{EventId: "e1", EventType: "ping", Environment: "moon", OccurredAt: timestamppb.Now(), Payload: []byte(`{}`)},
		{EventId: "e1", EventType: "ping", Environment: "production", Payload: []byte(`{}`)},
		{EventId: "e1", EventType: "ping", Environment: "production", OccurredAt: timestamppb.Now()},
		{EventId: "e1", EventType: "ping", Environment: "production", OccurredAt: timestamppb.Now(), Payload: []byte(`{}`), UserId: "not-uuid"},
		{EventId: "e1", EventType: "subscription.created", Environment: "production", OccurredAt: timestamppb.Now(), Payload: []byte(`not json`)},
		{EventId: "e1", EventType: "subscription.created", Environment: "production", OccurredAt: timestamppb.Now(), Payload: []byte(`{"data":{"status":"active"}}`)},
	}
	for i, msg := range cases {
		if _, err := handler.IngestEvent(ctx, connect.NewRequest(msg)); connect.CodeOf(err) != connect.CodeInvalidArgument {
			t.Fatalf("case %d error = %v, want invalid_argument", i, err)
		}
	}
}

func TestBatchSweepCleanupHandlers(t *testing.T) {
	events := &fakeEvents{}
	handler := newHandler(events)
	ctx := context.Background()

	batchResp, err := handler.ProcessBatch(ctx, connect.NewRequest(&usersv1.ProcessBatchRequest{BatchLimit: 5, Lease: durationpb.New(time.Minute)}))
	if err != nil || batchResp.Msg.GetApplied() != 0 {
		t.Fatalf("ProcessBatch = (%+v, %v)", batchResp.Msg, err)
	}
	if _, err := handler.ProcessBatch(ctx, connect.NewRequest(&usersv1.ProcessBatchRequest{BatchLimit: 5})); connect.CodeOf(err) != connect.CodeInvalidArgument {
		t.Fatalf("ProcessBatch without lease error = %v, want invalid_argument", err)
	}

	badEnv := connect.NewRequest(&usersv1.PaymentSweepRequest{Environment: "moon", BatchLimit: 5, SweepTime: timestamppb.Now()})
	if _, err := handler.Sweep(ctx, badEnv); connect.CodeOf(err) != connect.CodeInvalidArgument {
		t.Fatalf("Sweep bad env error = %v, want invalid_argument", err)
	}
	noTime := connect.NewRequest(&usersv1.PaymentSweepRequest{Environment: "production", BatchLimit: 5})
	if _, err := handler.Sweep(ctx, noTime); connect.CodeOf(err) != connect.CodeInvalidArgument {
		t.Fatalf("Sweep without time error = %v, want invalid_argument", err)
	}
	sweepResp, err := handler.Sweep(ctx, connect.NewRequest(&usersv1.PaymentSweepRequest{Environment: "production", BatchLimit: 5, SweepTime: timestamppb.Now()}))
	if err != nil || sweepResp.Msg.GetCanceled() != 0 {
		t.Fatalf("Sweep = (%+v, %v)", sweepResp.Msg, err)
	}

	cleanupResp, err := handler.Cleanup(ctx, connect.NewRequest(&usersv1.PaymentCleanupRequest{BatchLimit: 5, OlderThan: durationpb.New(time.Hour)}))
	if err != nil || cleanupResp.Msg.GetDeleted() != 3 {
		t.Fatalf("Cleanup = (%+v, %v), want 3 deleted", cleanupResp.Msg, err)
	}
}

func TestNilPaymentsServiceUnimplemented(t *testing.T) {
	handler := paymenthandlers.NewPayment(nil)
	ctx := context.Background()
	if _, err := handler.IngestEvent(ctx, connect.NewRequest(&usersv1.IngestEventRequest{})); connect.CodeOf(err) != connect.CodeUnimplemented {
		t.Fatalf("IngestEvent error = %v, want unimplemented", err)
	}
	if _, err := handler.ProcessBatch(ctx, connect.NewRequest(&usersv1.ProcessBatchRequest{})); connect.CodeOf(err) != connect.CodeUnimplemented {
		t.Fatalf("ProcessBatch error = %v, want unimplemented", err)
	}
	if _, err := handler.Sweep(ctx, connect.NewRequest(&usersv1.PaymentSweepRequest{})); connect.CodeOf(err) != connect.CodeUnimplemented {
		t.Fatalf("Sweep error = %v, want unimplemented", err)
	}
	if _, err := handler.Cleanup(ctx, connect.NewRequest(&usersv1.PaymentCleanupRequest{})); connect.CodeOf(err) != connect.CodeUnimplemented {
		t.Fatalf("Cleanup error = %v, want unimplemented", err)
	}
}

func TestHandlerServiceErrorBranches(t *testing.T) {
	ctx := context.Background()
	boom := errors.New("store down")

	events := &fakeEvents{createErr: boom}
	handler := newHandler(events)
	ingestReq := connect.NewRequest(&usersv1.IngestEventRequest{
		EventId: "e1", Environment: "production", EventType: "ping",
		OccurredAt: timestamppb.Now(), Payload: []byte(`{}`),
	})
	if _, err := handler.IngestEvent(ctx, ingestReq); connect.CodeOf(err) != connect.CodeInternal {
		t.Fatalf("IngestEvent error = %v, want internal", err)
	}

	claimEvents := &fakeEvents{claimErr: boom}
	handler = newHandler(claimEvents)
	batchReq := connect.NewRequest(&usersv1.ProcessBatchRequest{BatchLimit: 5, Lease: durationpb.New(time.Minute)})
	if _, err := handler.ProcessBatch(ctx, batchReq); connect.CodeOf(err) != connect.CodeInternal {
		t.Fatalf("ProcessBatch error = %v, want internal", err)
	}

	sweepHandler := newHandlerWith(&fakeEvents{}, fakeSubscriptions{listErr: boom})
	sweepReq := connect.NewRequest(&usersv1.PaymentSweepRequest{Environment: "production", BatchLimit: 5, SweepTime: timestamppb.Now()})
	if _, err := sweepHandler.Sweep(ctx, sweepReq); connect.CodeOf(err) != connect.CodeInternal {
		t.Fatalf("Sweep error = %v, want internal", err)
	}

	cleanupEvents := &fakeEvents{cleanupErr: boom}
	handler = newHandler(cleanupEvents)
	cleanupReq := connect.NewRequest(&usersv1.PaymentCleanupRequest{BatchLimit: 5, OlderThan: durationpb.New(time.Hour)})
	if _, err := handler.Cleanup(ctx, cleanupReq); connect.CodeOf(err) != connect.CodeInternal {
		t.Fatalf("Cleanup error = %v, want internal", err)
	}
}
