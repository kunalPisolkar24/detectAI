package boot

import (
	"context"
	"fmt"
	"net/http"
	"strconv"

	"github.com/kunalPisolkar24/detectAI/services/users/internal/config"
	"github.com/kunalPisolkar24/detectAI/services/users/internal/platform/auth/oauth"
	"github.com/kunalPisolkar24/detectAI/services/users/internal/platform/auth/token"
	"github.com/kunalPisolkar24/detectAI/services/users/internal/platform/cache/keys"
	"github.com/kunalPisolkar24/detectAI/services/users/internal/platform/cache/setup"
	"github.com/kunalPisolkar24/detectAI/services/users/internal/platform/client/chats"
	"github.com/kunalPisolkar24/detectAI/services/users/internal/platform/client/geo"
	"github.com/kunalPisolkar24/detectAI/services/users/internal/platform/client/inference"
	"github.com/kunalPisolkar24/detectAI/services/users/internal/platform/db"
	"github.com/kunalPisolkar24/detectAI/services/users/internal/platform/db/sqlc"
	"github.com/kunalPisolkar24/detectAI/services/users/internal/platform/observability"
	"github.com/kunalPisolkar24/detectAI/services/users/internal/repository"
)

type dependencies struct {
	dbClient        *db.Client
	repo            *repository.Postgres
	plane           setup.Plane
	access          token.AccessIssuer
	refresh         *token.RefreshTokens
	verifier        *oauth.Verifier
	locator         geo.Locator
	chatsClient     chats.Client
	inferenceClient inference.Client
	telemetry       observability.Telemetry
}

func newDependencies(ctx context.Context, cfg config.Config, lifecycle *lifecycle, telemetry observability.Telemetry) (*dependencies, error) {
	dbClient, err := connectDatabase(ctx, cfg, lifecycle, telemetry)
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
	locator, err := newGeoLocator(cfg, plane, lifecycle, telemetry)
	if err != nil {
		return nil, err
	}
	chatsClient, err := newChatsClient(cfg, telemetry)
	if err != nil {
		return nil, err
	}
	inferenceClient, err := newInferenceClient(cfg, telemetry)
	if err != nil {
		return nil, err
	}

	return &dependencies{
		dbClient:        dbClient,
		repo:            newRepository(dbClient),
		plane:           plane,
		access:          access,
		refresh:         refresh,
		verifier:        verifier,
		locator:         locator,
		chatsClient:     chatsClient,
		inferenceClient: inferenceClient,
		telemetry:       telemetry,
	}, nil
}

func newChatsClient(cfg config.Config, telemetry observability.Telemetry) (chats.Client, error) {
	if cfg.ChatsURL == "" {
		return chats.Null{}, nil
	}
	client, err := chats.New(cfg.ChatsURL, cfg.ChatsAPIKey, cfg.ChatsTimeout, telemetry)
	if err != nil {
		return nil, fmt.Errorf("boot: chats client: %w", err)
	}
	return client, nil
}

func newInferenceClient(cfg config.Config, telemetry observability.Telemetry) (inference.Client, error) {
	if cfg.InferenceURL == "" {
		return inference.Null{}, nil
	}
	client, err := inference.New(cfg.InferenceURL, cfg.InferenceAPIKey, cfg.InferenceTimeout, telemetry)
	if err != nil {
		return nil, fmt.Errorf("boot: inference client: %w", err)
	}
	return client, nil
}

func newGeoLocator(cfg config.Config, plane setup.Plane, lifecycle *lifecycle, telemetry observability.Telemetry) (geo.Locator, error) {
	if !cfg.GeoTrackingEnabled {
		return geo.Null{}, nil
	}
	client, err := geo.NewIPGeolocation(cfg.IPGeolocationAPIKey, telemetry)
	if err != nil {
		return nil, fmt.Errorf("boot: ipgeolocation: %w", err)
	}
	lifecycle.add("ipgeolocation", func(context.Context) error {
		client.Close()
		return nil
	})
	return geo.NewCached(client, plane.Store, keys.GeoIPTTL, telemetry), nil
}

func connectDatabase(ctx context.Context, cfg config.Config, lifecycle *lifecycle, telemetry observability.Telemetry) (*db.Client, error) {
	dbClient, err := db.ConnectWithRetry(ctx, cfg.DatabaseURL, connectRetryInterval, observability.NewPgTracer(telemetry))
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

func newOAuthVerifier(cfg config.Config) (*oauth.Verifier, error) {
	verifier, err := oauth.New(cfg.GoogleClientID)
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
