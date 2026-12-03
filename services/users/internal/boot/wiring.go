package boot

import (
	"context"
	"fmt"
	"net/http"
	"strconv"

	"github.com/kunalPisolkar24/detectAI/services/users/internal/cache/setup"
	"github.com/kunalPisolkar24/detectAI/services/users/internal/config"
	"github.com/kunalPisolkar24/detectAI/services/users/internal/db"
	"github.com/kunalPisolkar24/detectAI/services/users/internal/db/sqlc"
	oauthverifier "github.com/kunalPisolkar24/detectAI/services/users/internal/oauth"
	"github.com/kunalPisolkar24/detectAI/services/users/internal/repository"
	"github.com/kunalPisolkar24/detectAI/services/users/internal/token"
)

type dependencies struct {
	dbClient *db.Client
	repo     *repository.Postgres
	plane    setup.Plane
	access   token.AccessIssuer
	refresh  *token.RefreshTokens
	verifier *oauthverifier.Verifier
}

func newDependencies(ctx context.Context, cfg config.Config, lifecycle *lifecycle) (*dependencies, error) {
	dbClient, err := connectDatabase(ctx, cfg, lifecycle)
	if err != nil {
		return nil, err
	}

	plane := connectCache(ctx, cfg, lifecycle)

	access, err := newAccessIssuer(cfg)
	if err != nil {
		return nil, err
	}
	refresh, err := newRefreshTokens(cfg)
	if err != nil {
		return nil, err
	}
	verifier, err := newOAuthVerifier(cfg)
	if err != nil {
		return nil, err
	}

	return &dependencies{
		dbClient: dbClient,
		repo:     newRepository(dbClient),
		plane:    plane,
		access:   access,
		refresh:  refresh,
		verifier: verifier,
	}, nil
}

func connectDatabase(ctx context.Context, cfg config.Config, lifecycle *lifecycle) (*db.Client, error) {
	dbClient, err := db.ConnectWithRetry(ctx, cfg.DatabaseURL, connectRetryInterval)
	if err != nil {
		return nil, fmt.Errorf("boot: connect postgres: %w", err)
	}
	lifecycle.add("postgres", dbClient.Disconnect)
	return dbClient, nil
}

func connectCache(ctx context.Context, cfg config.Config, lifecycle *lifecycle) setup.Plane {
	plane, disconnect := setup.New(ctx, cfg.RedisEndpoint)
	lifecycle.add("redis", disconnect)
	return plane
}

func newAccessIssuer(cfg config.Config) (token.AccessIssuer, error) {
	access, err := token.NewAccessIssuer(cfg.TokenPrivateKey, cfg.AccessTokenTTL)
	if err != nil {
		return nil, fmt.Errorf("boot: access token issuer: %w", err)
	}
	return access, nil
}

func newRefreshTokens(cfg config.Config) (*token.RefreshTokens, error) {
	refresh, err := token.NewRefreshTokens(cfg.RefreshTokenTTL)
	if err != nil {
		return nil, fmt.Errorf("boot: refresh tokens: %w", err)
	}
	return refresh, nil
}

func newOAuthVerifier(cfg config.Config) (*oauthverifier.Verifier, error) {
	verifier, err := oauthverifier.New(cfg.GoogleClientID)
	if err != nil {
		return nil, fmt.Errorf("boot: oauth verifier: %w", err)
	}
	return verifier, nil
}

func newRepository(dbClient *db.Client) *repository.Postgres {
	return repository.New(sqlc.New(dbClient.Pool()), dbClient.Pool())
}

func newHTTPServer(cfg config.Config, handler http.Handler) *http.Server {
	protocols := new(http.Protocols)
	protocols.SetHTTP1(true)
	return &http.Server{
		Addr:      ":" + strconv.Itoa(cfg.Port),
		Handler:   handler,
		Protocols: protocols,
	}
}
