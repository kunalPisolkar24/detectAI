package token_test

import (
	"bytes"
	"crypto/ed25519"
	"errors"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"

	"github.com/kunalPisolkar24/detectAI/services/users/internal/platform/auth/token"
)

func testKey(t *testing.T) ed25519.PrivateKey {
	t.Helper()
	_, key, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatalf("GenerateKey: %v", err)
	}
	return key
}

func TestAccessRoundTrip(t *testing.T) {
	key := testKey(t)
	issuer, err := token.NewAccessIssuer(key, 15*time.Minute)
	if err != nil {
		t.Fatalf("NewAccessIssuer: %v", err)
	}
	verifier, err := token.NewAccessVerifier(key.Public().(ed25519.PublicKey))
	if err != nil {
		t.Fatalf("NewAccessVerifier: %v", err)
	}

	userID := uuid.New()
	raw, expiresAt, err := issuer.Issue(userID, 3)
	if err != nil {
		t.Fatalf("Issue: %v", err)
	}
	if raw == "" || expiresAt.IsZero() {
		t.Fatalf("Issue = (%q, %v)", raw, expiresAt)
	}

	claims, err := verifier.Verify(raw)
	if err != nil {
		t.Fatalf("Verify: %v", err)
	}
	if claims.UserID != userID || claims.Version != 3 {
		t.Fatalf("claims = %+v, want user %s version 3", claims, userID)
	}
}

func TestAccessRejectsBadInputs(t *testing.T) {
	key := testKey(t)

	if _, err := token.NewAccessIssuer(key[:10], time.Minute); !errors.Is(err, token.ErrInvalidKey) {
		t.Fatalf("short key error = %v, want ErrInvalidKey", err)
	}
	if _, err := token.NewAccessIssuer(key, 0); !errors.Is(err, token.ErrInvalidTTL) {
		t.Fatalf("zero ttl error = %v, want ErrInvalidTTL", err)
	}
	if _, err := token.NewAccessVerifier(key.Public().(ed25519.PublicKey)[:10]); !errors.Is(err, token.ErrInvalidKey) {
		t.Fatalf("short public key error = %v, want ErrInvalidKey", err)
	}

	issuer, err := token.NewAccessIssuer(key, time.Minute)
	if err != nil {
		t.Fatalf("NewAccessIssuer: %v", err)
	}
	otherKey := testKey(t)
	verifier, err := token.NewAccessVerifier(otherKey.Public().(ed25519.PublicKey))
	if err != nil {
		t.Fatalf("NewAccessVerifier: %v", err)
	}

	raw, _, err := issuer.Issue(uuid.New(), 1)
	if err != nil {
		t.Fatalf("Issue: %v", err)
	}
	if _, err := verifier.Verify(raw); !errors.Is(err, token.ErrInvalidToken) {
		t.Fatalf("wrong-key Verify error = %v, want ErrInvalidToken", err)
	}
	if _, err := verifier.Verify("not-a-token"); !errors.Is(err, token.ErrInvalidToken) {
		t.Fatalf("garbage Verify error = %v, want ErrInvalidToken", err)
	}
	if _, err := verifier.Verify(raw + "x"); err == nil {
		t.Fatal("tampered token unexpectedly verified")
	}
}

func TestExpiredAccessTokenRejected(t *testing.T) {
	key := testKey(t)
	issuer, err := token.NewAccessIssuer(key, time.Nanosecond)
	if err != nil {
		t.Fatalf("NewAccessIssuer: %v", err)
	}
	verifier, err := token.NewAccessVerifier(key.Public().(ed25519.PublicKey))
	if err != nil {
		t.Fatalf("NewAccessVerifier: %v", err)
	}
	raw, _, err := issuer.Issue(uuid.New(), 1)
	if err != nil {
		t.Fatalf("Issue: %v", err)
	}
	time.Sleep(5 * time.Millisecond)
	if _, err := verifier.Verify(raw); !errors.Is(err, token.ErrInvalidToken) {
		t.Fatalf("expired Verify error = %v, want ErrInvalidToken", err)
	}
}

func TestRefreshTokens(t *testing.T) {
	if _, err := token.NewRefreshTokens(0); !errors.Is(err, token.ErrInvalidTTL) {
		t.Fatalf("zero ttl error = %v, want ErrInvalidTTL", err)
	}

	tokens, err := token.NewRefreshTokens(time.Hour)
	if err != nil {
		t.Fatalf("NewRefreshTokens: %v", err)
	}
	before := time.Now().UTC()
	first, err := tokens.New()
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	second, err := tokens.New()
	if err != nil {
		t.Fatalf("New second: %v", err)
	}
	if bytes.Equal(first.Hash, second.Hash) {
		t.Fatal("two refresh tokens share a hash")
	}
	if len(first.Hash) != 32 {
		t.Fatalf("hash length = %d, want 32 (sha256)", len(first.Hash))
	}
	if first.ExpiresAt.Before(before.Add(time.Hour)) || first.ExpiresAt.After(time.Now().UTC().Add(time.Hour+time.Minute)) {
		t.Fatalf("expiresAt = %v, want ~1h out", first.ExpiresAt)
	}
}

func TestVerifyRejectsNonUUIDSubject(t *testing.T) {
	key := testKey(t)
	issuer, err := token.NewAccessIssuer(key, time.Minute)
	if err != nil {
		t.Fatalf("NewAccessIssuer: %v", err)
	}
	verifier, err := token.NewAccessVerifier(key.Public().(ed25519.PublicKey))
	if err != nil {
		t.Fatalf("NewAccessVerifier: %v", err)
	}
	_ = issuer

	// Forge a correctly-signed token whose subject is not a UUID.
	claims := token.Claims{RegisteredClaims: jwt.RegisteredClaims{
		Subject:   "not-a-uuid",
		IssuedAt:  jwt.NewNumericDate(time.Now().UTC()),
		ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour).UTC()),
	}}
	raw, err := jwt.NewWithClaims(jwt.SigningMethodEdDSA, claims).SignedString(key)
	if err != nil {
		t.Fatalf("sign forged: %v", err)
	}
	if _, err := verifier.Verify(raw); !errors.Is(err, token.ErrInvalidToken) {
		t.Fatalf("Verify forged error = %v, want ErrInvalidToken", err)
	}
}
