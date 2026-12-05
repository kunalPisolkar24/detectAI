package apierrors

import (
	"errors"
	"log/slog"

	"connectrpc.com/connect"

	"github.com/kunalPisolkar24/detectAI/services/users/internal/models"
	"github.com/kunalPisolkar24/detectAI/services/users/internal/platform/auth/password"
	"github.com/kunalPisolkar24/detectAI/services/users/internal/platform/auth/token"
	"github.com/kunalPisolkar24/detectAI/services/users/internal/services"
)

func Unauthenticated() error {
	return connect.NewError(connect.CodeUnauthenticated, errors.New("authentication failed"))
}

func ConnectError(err error) error {
	if err == nil {
		return nil
	}

	var code connect.Code
	var message, oauthCode string
	switch {
	case errors.Is(err, services.ErrOAuthVerification):
		code, message, oauthCode = connect.CodeUnauthenticated, "authentication failed", "verification_failed"
	case errors.Is(err, services.ErrInvalidCredentials),
		errors.Is(err, models.ErrInvalidToken),
		errors.Is(err, token.ErrInvalidToken):
		code, message = connect.CodeUnauthenticated, "authentication failed"
	case errors.Is(err, services.ErrOAuthEmailUnverified):
		code, message, oauthCode = connect.CodeFailedPrecondition, "email unverified", "email_unverified"
	case errors.Is(err, services.ErrOAuthProviderLinked):
		code, message, oauthCode = connect.CodeAlreadyExists, "already exists", "provider_linked"
	case errors.Is(err, models.ErrEmailTaken), errors.Is(err, models.ErrConflict):
		code, message = connect.CodeAlreadyExists, "already exists"
	case errors.Is(err, models.ErrNotFound):
		code, message = connect.CodeNotFound, "not found"
	case errors.Is(err, models.ErrUnavailable):
		code, message = connect.CodeUnavailable, "service unavailable"
	case errors.Is(err, services.ErrInvalidInput), errors.Is(err, password.ErrTooLong):
		code, message = connect.CodeInvalidArgument, "invalid argument"
	default:
		slog.Warn("handler: unexpected service error", "error", err)
		code, message = connect.CodeInternal, "internal error"
	}
	result := connect.NewError(code, errors.New(message))
	if oauthCode != "" {
		result.Meta().Set("oauth-error", oauthCode)
	}
	return result
}

func Unimplemented() error {
	return connect.NewError(connect.CodeUnimplemented, errors.New("not implemented"))
}
