package activity

import (
	"context"
	auth "github.com/kunalPisolkar24/detectAI/services/users/internal/handlers/interceptors/auth"
	"log/slog"
	"time"

	connectrpc "connectrpc.com/connect"
	"github.com/google/uuid"

	"github.com/kunalPisolkar24/detectAI/services/users/internal/platform/cache/keys"
	"github.com/kunalPisolkar24/detectAI/services/users/internal/platform/cache/store"
)

type SessionToucher interface {
	TouchSession(ctx context.Context, id uuid.UUID, seenAt, expiresAt time.Time, maxAge time.Duration) (bool, error)
}

func NewSessionActivityInterceptor(touch SessionToucher, cache store.Store, logger *slog.Logger, sessionTTL, sessionMaxLifetime time.Duration) connectrpc.UnaryInterceptorFunc {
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
			if _, err := touch.TouchSession(ctx, id, now, now.Add(sessionTTL), sessionMaxLifetime); err != nil {
				logger.WarnContext(ctx, "handlers: session activity update failed", "error", err)
			}
			return next(ctx, req)
		}
	}
}
