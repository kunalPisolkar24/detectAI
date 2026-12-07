// Package oauth verifies third-party identity proofs with the providers.
package oauth

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/MicahParks/keyfunc/v3"
	"github.com/golang-jwt/jwt/v5"

	authmodels "github.com/kunalPisolkar24/detectAI/services/users/internal/models/auth"
)

const (
	googleCertsURL  = "https://www.googleapis.com/oauth2/v3/certs"
	githubUserURL   = "https://api.github.com/user"
	githubEmailURL  = "https://api.github.com/user/emails"
	maxProviderBody = 1 << 20
)

type Verifier struct {
	googleClientID string
	googleKeys     keyfunc.Keyfunc
	httpClient     *http.Client
	githubUserURL  string
	githubEmailURL string
}

func New(googleClientID string) (*Verifier, error) {
	return NewWithEndpoints(googleClientID, googleCertsURL, githubUserURL, githubEmailURL)
}

// NewWithEndpoints builds a Verifier against explicit provider endpoints;
// production wires the defaults through New.
func NewWithEndpoints(googleClientID, certsURL, userURL, emailURL string) (*Verifier, error) {
	if strings.TrimSpace(googleClientID) == "" {
		return nil, fmt.Errorf("oauth: GOOGLE_CLIENT_ID is required")
	}

	keys, err := keyfunc.NewDefaultOverrideCtx(context.Background(), []string{certsURL}, keyfunc.Override{
		HTTPTimeout:     5 * time.Second,
		RefreshInterval: time.Hour,
		RefreshErrorHandlerFunc: func(string) func(context.Context, error) {
			return func(_ context.Context, err error) {
				slog.Warn("oauth: google jwks refresh failed", "error", err)
			}
		},
	})
	if err != nil {
		return nil, fmt.Errorf("oauth: google jwks: %w", err)
	}

	return &Verifier{
		googleClientID: googleClientID,
		googleKeys:     keys,
		httpClient:     &http.Client{Timeout: 5 * time.Second},
		githubUserURL:  userURL,
		githubEmailURL: emailURL,
	}, nil
}

func (v *Verifier) Verify(ctx context.Context, provider authmodels.Provider, credential string) (authmodels.OAuthProfile, error) {
	switch provider {
	case authmodels.ProviderGoogle:
		return v.verifyGoogle(ctx, credential)
	case authmodels.ProviderGitHub:
		return v.verifyGitHub(ctx, credential)
	default:
		return authmodels.OAuthProfile{}, fmt.Errorf("oauth: unsupported provider %q", provider)
	}
}

type googleClaims struct {
	jwt.RegisteredClaims
	Email         string `json:"email"`
	EmailVerified bool   `json:"email_verified"`
	GivenName     string `json:"given_name"`
	FamilyName    string `json:"family_name"`
	Name          string `json:"name"`
	Picture       string `json:"picture"`
}

func (v *Verifier) verifyGoogle(ctx context.Context, idToken string) (authmodels.OAuthProfile, error) {
	claims := new(googleClaims)
	_, err := jwt.ParseWithClaims(idToken, claims, v.googleKeys.KeyfuncCtx(ctx), jwt.WithValidMethods([]string{"RS256"}))
	if err != nil {
		return authmodels.OAuthProfile{}, fmt.Errorf("oauth: parse google id token: %w", err)
	}

	if !slices.Contains([]string{"https://accounts.google.com", "accounts.google.com"}, claims.Issuer) {
		return authmodels.OAuthProfile{}, fmt.Errorf("oauth: google id token has unexpected issuer")
	}
	if !slices.Contains(claims.Audience, v.googleClientID) {
		return authmodels.OAuthProfile{}, fmt.Errorf("oauth: google id token has unexpected audience")
	}
	if claims.Subject == "" || claims.Email == "" {
		return authmodels.OAuthProfile{}, fmt.Errorf("oauth: google id token is missing subject or email")
	}

	return authmodels.OAuthProfile{
		Provider:          authmodels.ProviderGoogle,
		ProviderAccountID: claims.Subject,
		Email:             claims.Email,
		EmailVerified:     claims.EmailVerified,
		FirstName:         claims.GivenName,
		LastName:          claims.FamilyName,
		Name:              claims.Name,
		Image:             claims.Picture,
	}, nil
}

type githubUser struct {
	ID        int64  `json:"id"`
	Login     string `json:"login"`
	Name      string `json:"name"`
	AvatarURL string `json:"avatar_url"`
}

type githubEmail struct {
	Email    string `json:"email"`
	Primary  bool   `json:"primary"`
	Verified bool   `json:"verified"`
}

func (v *Verifier) verifyGitHub(ctx context.Context, accessToken string) (authmodels.OAuthProfile, error) {
	var user githubUser
	if err := v.fetch(ctx, v.githubUserURL, accessToken, &user); err != nil {
		return authmodels.OAuthProfile{}, fmt.Errorf("oauth: github user: %w", err)
	}
	if user.ID == 0 {
		return authmodels.OAuthProfile{}, fmt.Errorf("oauth: github user has no id")
	}

	var emails []githubEmail
	if err := v.fetch(ctx, v.githubEmailURL, accessToken, &emails); err != nil {
		return authmodels.OAuthProfile{}, fmt.Errorf("oauth: github emails: %w", err)
	}
	email := ""
	for _, candidate := range emails {
		if candidate.Primary && candidate.Verified {
			email = candidate.Email
			break
		}
	}
	if email == "" {
		return authmodels.OAuthProfile{}, fmt.Errorf("oauth: github has no primary verified email")
	}

	firstName, lastName, _ := strings.Cut(user.Name, " ")
	if firstName == "" {
		firstName = user.Login
	}

	return authmodels.OAuthProfile{
		Provider:          authmodels.ProviderGitHub,
		ProviderAccountID: strconv.FormatInt(user.ID, 10),
		Email:             email,
		EmailVerified:     true,
		FirstName:         firstName,
		LastName:          lastName,
		Name:              user.Name,
		Image:             user.AvatarURL,
	}, nil
}

func (v *Verifier) fetch(ctx context.Context, url, accessToken string, target any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "detectai-users")

	resp, err := v.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1024))
		return fmt.Errorf("unexpected status %d", resp.StatusCode)
	}
	return json.NewDecoder(io.LimitReader(resp.Body, maxProviderBody)).Decode(target)
}
