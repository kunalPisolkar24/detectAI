package usage

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/kunalPisolkar24/detectAI/services/users/internal/db/sqlc"
	"github.com/kunalPisolkar24/detectAI/services/users/internal/models"
	"github.com/kunalPisolkar24/detectAI/services/users/internal/repository/pgutil"
)

func (r *UsageStore) ConsumeUsage(ctx context.Context, userID uuid.UUID, day time.Time, limit int) (models.UsageDecision, error) {
	row, err := r.queries.ConsumeUsage(ctx, sqlc.ConsumeUsageParams{
		UserID:     userID,
		Day:        pgutil.Date(day),
		DailyLimit: int32(limit),
	})
	if err != nil {
		return models.UsageDecision{}, pgutil.Wrap("consume usage", err, nil, nil)
	}
	return models.UsageDecision{
		Allowed:    row.Allowed,
		UsageDay:   row.UsageDay.Time,
		DailyCount: int(row.DailyCount),
		TotalCount: row.TotalCount,
	}, nil
}

func (r *UsageStore) GetUsage(ctx context.Context, userID uuid.UUID, day time.Time, limit int) (models.Usage, error) {
	row, err := r.queries.GetUsage(ctx, sqlc.GetUsageParams{
		UserID:     userID,
		Day:        pgutil.Date(day),
		DailyLimit: int32(limit),
	})
	if err != nil {
		return models.Usage{}, pgutil.Wrap("get usage", err, nil, nil)
	}
	return models.Usage{
		UsageDay:   row.UsageDay.Time,
		DailyCount: int(row.DailyCount),
		TotalCount: row.TotalCount,
		Remaining:  int(row.Remaining),
	}, nil
}
