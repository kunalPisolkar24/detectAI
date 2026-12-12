// Package services holds the contracts shared by the use cases and their callers.
package services

import (
	"context"
	"errors"

	"github.com/google/uuid"

	authmodels "github.com/kunalPisolkar24/detectAI/services/users/internal/models/auth"
)

var (
	ErrInvalidCredentials   = errors.New("services: invalid credentials")
	ErrInvalidInput         = errors.New("services: invalid input")
	ErrOAuthVerification    = errors.New("services: oauth verification failed")
	ErrOAuthEmailUnverified = errors.New("services: oauth email unverified")
	ErrOAuthProviderLinked  = errors.New("services: oauth provider already linked")
	ErrOAuthEmailMismatch   = errors.New("services: oauth email does not match account email")
	ErrLimitExceeded        = errors.New("services: usage limit exceeded")
)

type AuthSession struct {
	SessionID uuid.UUID
	User      authmodels.User
}

type UserCacheInvalidator interface {
	Invalidate(ctx context.Context, id uuid.UUID) error
}
