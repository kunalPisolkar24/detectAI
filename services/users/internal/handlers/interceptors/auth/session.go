package auth

import (
	"context"
	"errors"
	"net/http"
	"time"

	connectrpc "connectrpc.com/connect"
	"github.com/google/uuid"

	"github.com/kunalPisolkar24/detectAI/services/users/internal/handlers/apierrors"
	"github.com/kunalPisolkar24/detectAI/services/users/internal/models"
	authmodels "github.com/kunalPisolkar24/detectAI/services/users/internal/models/auth"
	"github.com/kunalPisolkar24/detectAI/services/users/internal/platform/observability"
	usersv1connect "github.com/kunalPisolkar24/detectAI/services/users/proto/users/usersv1connect"
)

type SessionLookup interface {
	GetSessionByID(ctx context.Context, id uuid.UUID) (authmodels.SessionLookup, error)
}

type userIDContextKey struct{}

func UserIDFrom(ctx context.Context) (uuid.UUID, bool) {
	userID, ok := ctx.Value(userIDContextKey{}).(uuid.UUID)
	return userID, ok
}

var authenticatedProcedures = map[string]bool{
	usersv1connect.UserServiceGetMeProcedure:                       true,
	usersv1connect.UserServiceGetUsageProcedure:                    true,
	usersv1connect.UserServiceLogoutProcedure:                      true,
	usersv1connect.UserServiceLogoutAllProcedure:                   true,
	usersv1connect.UserServiceListSessionsProcedure:                true,
	usersv1connect.UserServiceRevokeSessionProcedure:               true,
	usersv1connect.UserServiceUpdateProfileProcedure:               true,
	usersv1connect.UserServiceListLinkedAccountsProcedure:          true,
	usersv1connect.UserServiceLinkOAuthAccountProcedure:            true,
	usersv1connect.ChatServiceCreateChatProcedure:                  true,
	usersv1connect.ChatServiceGetChatProcedure:                     true,
	usersv1connect.ChatServiceListChatsProcedure:                   true,
	usersv1connect.ChatServiceRenameChatProcedure:                  true,
	usersv1connect.ChatServiceDeleteChatProcedure:                  true,
	usersv1connect.ChatServiceSaveUserMessageProcedure:             true,
	usersv1connect.ChatServiceSaveAnalysisMessageProcedure:         true,
	usersv1connect.ChatServiceGetChatHistoryProcedure:              true,
	usersv1connect.InferenceServiceDetectProcedure:                 true,
	usersv1connect.InferenceServiceAnalyzeDocumentProcedure:        true,
	usersv1connect.PaymentServiceGetSubscriptionProcedure:          true,
	usersv1connect.PaymentServiceListTransactionsProcedure:         true,
	usersv1connect.PaymentServiceListPaymentMethodsProcedure:       true,
	usersv1connect.PaymentServiceGetTransactionInvoiceURLProcedure: true,
	usersv1connect.PaymentServiceCancelSubscriptionProcedure:       true,
	usersv1connect.PaymentServicePauseSubscriptionProcedure:        true,
	usersv1connect.PaymentServiceResumeSubscriptionProcedure:       true,
	usersv1connect.PaymentServiceRemoveScheduledChangeProcedure:    true,
}

func authenticateSession(ctx context.Context, header http.Header, sessions SessionLookup, telemetry observability.Telemetry) (context.Context, error) {
	refuse := func(err error) (context.Context, error) {
		recordAuthRefusal(telemetry, observability.AuthRefusalSession)
		return nil, err
	}
	id, err := SessionID(header)
	if err != nil {
		return refuse(err)
	}
	if sessions == nil {
		return refuse(apierrors.Unauthenticated())
	}

	lookup, err := sessions.GetSessionByID(ctx, id)
	if err != nil {
		if errors.Is(err, models.ErrInvalidToken) || errors.Is(err, models.ErrNotFound) {
			return refuse(apierrors.Unauthenticated())
		}
		return nil, apierrors.ConnectError(err)
	}
	if lookup.Session.RevokedAt.Valid || !lookup.Session.ExpiresAt.After(time.Now()) {
		return refuse(apierrors.Unauthenticated())
	}

	return context.WithValue(ctx, userIDContextKey{}, lookup.Session.UserID), nil
}

func NewUserAuthInterceptor(sessions SessionLookup, telemetry observability.Telemetry) connectrpc.UnaryInterceptorFunc {
	return func(next connectrpc.UnaryFunc) connectrpc.UnaryFunc {
		return func(ctx context.Context, req connectrpc.AnyRequest) (connectrpc.AnyResponse, error) {
			if !authenticatedProcedures[req.Spec().Procedure] {
				return next(ctx, req)
			}
			authedCtx, err := authenticateSession(ctx, req.Header(), sessions, telemetry)
			if err != nil {
				return nil, err
			}
			return next(authedCtx, req)
		}
	}
}

// NewUserAuthStreamingInterceptor is the streaming counterpart of
// NewUserAuthInterceptor; unary interceptors do not see streaming calls.
func NewUserAuthStreamingInterceptor(sessions SessionLookup, telemetry observability.Telemetry) connectrpc.Interceptor {
	return streamingInterceptorFunc(func(next connectrpc.StreamingHandlerFunc) connectrpc.StreamingHandlerFunc {
		return func(ctx context.Context, conn connectrpc.StreamingHandlerConn) error {
			if !authenticatedProcedures[conn.Spec().Procedure] {
				return next(ctx, conn)
			}
			authedCtx, err := authenticateSession(ctx, conn.RequestHeader(), sessions, telemetry)
			if err != nil {
				return err
			}
			return next(authedCtx, conn)
		}
	})
}
