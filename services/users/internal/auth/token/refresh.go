package token

import (
	"crypto/rand"
	"crypto/sha256"
	"fmt"
	"time"
)

const refreshTokenBytes = 32

type RefreshToken struct {
	Hash      []byte
	ExpiresAt time.Time
}

type RefreshTokens struct {
	ttl time.Duration
	now func() time.Time
}

func NewRefreshTokens(ttl time.Duration) (*RefreshTokens, error) {
	if ttl <= 0 {
		return nil, ErrInvalidTTL
	}
	return &RefreshTokens{ttl: ttl, now: time.Now}, nil
}

func (r *RefreshTokens) New() (RefreshToken, error) {
	raw := make([]byte, refreshTokenBytes)
	if _, err := rand.Read(raw); err != nil {
		return RefreshToken{}, fmt.Errorf("token: generate refresh token: %w", err)
	}
	sum := sha256.Sum256(raw)
	return RefreshToken{
		Hash:      sum[:],
		ExpiresAt: r.now().UTC().Add(r.ttl),
	}, nil
}
