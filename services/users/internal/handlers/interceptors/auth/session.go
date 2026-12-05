package auth

import (
	"context"
	"errors"
	"github.com/kunalPisolkar24/detectAI/services/users/internal/handlers/apierrors"
	authmodels "github.com/kunalPisolkar24/detectAI/services/users/internal/models/auth"
	"time"

	connectrpc "connectrpc.com/connect"
	"github.com/google/uuid"

	"github.com/kunalPisolkar24/detectAI/services/users/internal/models"
	usersv1connect "github.com/kunalPisolkar24/detectAI/services/users/proto/usersv1connect"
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
	usersv1connect.UserServiceGetMeProcedure:         true,
	usersv1connect.UserServiceLogoutProcedure:        true,
	usersv1connect.UserServiceLogoutAllProcedure:     true,
	usersv1connect.UserServiceListSessionsProcedure:  true,
	usersv1connect.UserServiceRevokeSessionProcedure: true,
	usersv1connect.AuthServiceRefreshProcedure:       true,
}

func NewUserAuthInterceptor(sessions SessionLookup) connectrpc.UnaryInterceptorFunc {
	return func(next connectrpc.UnaryFunc) connectrpc.UnaryFunc {
		return func(ctx context.Context, req connectrpc.AnyRequest) (connectrpc.AnyResponse, error) {
			if !authenticatedProcedures[req.Spec().Procedure] {
				return next(ctx, req)
			}

			id, err := SessionID(req.Header())
			if err != nil {
				return nil, err
			}
			if sessions == nil {
				return nil, apierrors.Unauthenticated()
			}

			lookup, err := sessions.GetSessionByID(ctx, id)
			if err != nil {
				if errors.Is(err, models.ErrInvalidToken) || errors.Is(err, models.ErrNotFound) {
					return nil, apierrors.Unauthenticated()
				}
				return nil, apierrors.ConnectError(err)
			}
			if lookup.Session.RevokedAt.Valid || !lookup.Session.ExpiresAt.After(time.Now()) {
				return nil, apierrors.Unauthenticated()
			}

			return next(context.WithValue(ctx, userIDContextKey{}, lookup.Session.UserID), req)
		}
	}
}
