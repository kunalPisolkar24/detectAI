package activity

import (
	"context"
	auth "github.com/kunalPisolkar24/detectAI/services/users/internal/handlers/interceptors/auth"
	"time"

	connectrpc "connectrpc.com/connect"

	"github.com/kunalPisolkar24/detectAI/services/users/internal/platform/cache/keys"
	authrepo "github.com/kunalPisolkar24/detectAI/services/users/internal/repository/auth"
)

func NewSessionActivityInterceptor(deps Dependencies) connectrpc.UnaryInterceptorFunc {
	touch, cache, logger := deps.Touch, deps.Cache, deps.Logger
	sessionTTL, sessionMaxLifetime := deps.SessionTTL, deps.SessionMaxLifetime
	return func(next connectrpc.UnaryFunc) connectrpc.UnaryFunc {
		return func(ctx context.Context, req connectrpc.AnyRequest) (connectrpc.AnyResponse, error) {
			if _, ok := auth.UserIDFrom(ctx); !ok || touch == nil {
				return next(ctx, req)
			}
			id, err := auth.SessionID(req.Header())
			if err != nil {
				return next(ctx, req)
			}

			key := keys.DataKey(keys.SessionTouchResource(id.String()))
			var seen int64
			found, err := cache.Get(ctx, key, &seen)
			if err != nil {
				logger.WarnContext(ctx, "handlers: session activity cache read failed", "error", err)
			} else if found {
				return next(ctx, req)
			}
			if err := cache.Set(ctx, key, time.Now().Unix(), keys.SessionTouchTTL); err != nil {
				logger.WarnContext(ctx, "handlers: session activity cache write failed", "error", err)
			}

			now := time.Now()
			if _, err := touch.TouchSession(ctx, authrepo.TouchSessionInput{ID: id, SeenAt: now, ExpiresAt: now.Add(sessionTTL), MaxAge: sessionMaxLifetime}); err != nil {
				logger.WarnContext(ctx, "handlers: session activity update failed", "error", err)
			}
			return next(ctx, req)
		}
	}
}
