package repository

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/kunalPisolkar24/detectAI/services/users/internal/db/sqlc"
	"github.com/kunalPisolkar24/detectAI/services/users/internal/models"
)

type UsageCounterRepository interface {
	ConsumeUsage(ctx context.Context, userID uuid.UUID, day time.Time, limit int) (models.UsageDecision, error)
	GetUsage(ctx context.Context, userID uuid.UUID, day time.Time, limit int) (models.Usage, error)
}

func (r *Postgres) ConsumeUsage(ctx context.Context, userID uuid.UUID, day time.Time, limit int) (models.UsageDecision, error) {
	row, err := r.queries.ConsumeUsage(ctx, sqlc.ConsumeUsageParams{
		UserID:     userID,
		Day:        date(day),
		DailyLimit: int32(limit),
	})
	if err != nil {
		return models.UsageDecision{}, wrap("consume usage", err, nil, nil)
	}
	return models.UsageDecision{
		Allowed:    row.Allowed,
		UsageDay:   row.UsageDay.Time,
		DailyCount: int(row.DailyCount),
		TotalCount: row.TotalCount,
	}, nil
}

func (r *Postgres) GetUsage(ctx context.Context, userID uuid.UUID, day time.Time, limit int) (models.Usage, error) {
	row, err := r.queries.GetUsage(ctx, sqlc.GetUsageParams{
		UserID:     userID,
		Day:        date(day),
		DailyLimit: int32(limit),
	})
	if err != nil {
		return models.Usage{}, wrap("get usage", err, nil, nil)
	}
	return models.Usage{
		UsageDay:   row.UsageDay.Time,
		DailyCount: int(row.DailyCount),
		TotalCount: row.TotalCount,
		Remaining:  int(row.Remaining),
	}, nil
}
