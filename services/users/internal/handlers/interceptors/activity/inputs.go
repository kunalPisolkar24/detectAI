package activity

import (
	"log/slog"
	"time"

	"github.com/kunalPisolkar24/detectAI/services/users/internal/platform/cache/store"
)

type Dependencies struct {
	Touch              SessionToucher
	Cache              store.Store
	Logger             *slog.Logger
	SessionTTL         time.Duration
	SessionMaxLifetime time.Duration
}
