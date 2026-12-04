package auth

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/kunalPisolkar24/detectAI/services/users/internal/db/sqlc"
	"github.com/kunalPisolkar24/detectAI/services/users/internal/models"
	"github.com/kunalPisolkar24/detectAI/services/users/internal/repository/pgutil"
)

func (r *AuthStore) CreateAuthIdentity(ctx context.Context, identity models.Identity) error {
	err := r.queries.CreateAuthIdentity(ctx, sqlc.CreateAuthIdentityParams{
		ID:                identity.ID,
		UserID:            identity.UserID,
		Provider:          string(identity.Provider),
		ProviderAccountID: identity.ProviderAccountID,
		ProviderEmail:     pgutil.Text(identity.ProviderEmail),
		PasswordHash:      pgutil.Text(identity.PasswordHash),
	})
	return pgutil.Wrap("create auth identity", err, models.ErrNotFound, models.ErrConflict)
}

func (r *AuthStore) GetAuthIdentity(ctx context.Context, provider models.Provider, accountID string) (models.Identity, error) {
	row, err := r.queries.GetAuthIdentity(ctx, sqlc.GetAuthIdentityParams{
		Provider:          string(provider),
		ProviderAccountID: accountID,
	})
	if err != nil {
		return models.Identity{}, pgutil.Wrap("get auth identity", err, models.ErrNotFound, nil)
	}
	return identityFrom(
		row.ID, row.UserID, row.Provider, row.ProviderAccountID, row.ProviderEmail,
		row.CreatedAt, row.UpdatedAt,
	), nil
}

func (r *AuthStore) ListAuthIdentitiesForUser(ctx context.Context, userID uuid.UUID) ([]models.Identity, error) {
	rows, err := r.queries.ListAuthIdentitiesForUser(ctx, userID)
	if err != nil {
		return nil, pgutil.Wrap("list auth identities for user", err, models.ErrNotFound, nil)
	}
	identities := make([]models.Identity, 0, len(rows))
	for _, row := range rows {
		identities = append(identities, identityFrom(
			row.ID, row.UserID, row.Provider, row.ProviderAccountID, row.ProviderEmail,
			row.CreatedAt, row.UpdatedAt,
		))
	}
	return identities, nil
}

func (r *AuthStore) UpdateAuthIdentityEmail(ctx context.Context, id uuid.UUID, email string) error {
	err := r.queries.UpdateAuthIdentityEmail(ctx, sqlc.UpdateAuthIdentityEmailParams{
		ID:            id,
		ProviderEmail: email,
	})
	return pgutil.Wrap("update auth identity email", err, nil, nil)
}

func (r *AuthStore) DeleteAuthIdentity(ctx context.Context, id uuid.UUID) error {
	return pgutil.Wrap("delete auth identity", r.queries.DeleteAuthIdentity(ctx, id), nil, nil)
}

func identityFrom(
	id, userID uuid.UUID,
	provider, accountID, email string,
	createdAt, updatedAt pgtype.Timestamptz,
) models.Identity {
	return models.Identity{
		ID:                id,
		UserID:            userID,
		Provider:          models.Provider(provider),
		ProviderAccountID: accountID,
		ProviderEmail:     pgutil.NullString(email),
		CreatedAt:         createdAt.Time,
		UpdatedAt:         updatedAt.Time,
	}
}
