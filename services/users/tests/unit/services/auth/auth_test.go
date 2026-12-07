package auth_test

import (
	"context"
	"crypto/ed25519"
	"database/sql"
	"errors"
	"net/netip"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/kunalPisolkar24/detectAI/services/users/internal/models"
	authmodels "github.com/kunalPisolkar24/detectAI/services/users/internal/models/auth"
	"github.com/kunalPisolkar24/detectAI/services/users/internal/platform/auth/password"
	"github.com/kunalPisolkar24/detectAI/services/users/internal/platform/auth/token"
	"github.com/kunalPisolkar24/detectAI/services/users/internal/platform/cache/lock"
	"github.com/kunalPisolkar24/detectAI/services/users/internal/platform/client/geo"
	"github.com/kunalPisolkar24/detectAI/services/users/internal/services"
	authsvc "github.com/kunalPisolkar24/detectAI/services/users/internal/services/auth"
)

type fakeStore struct {
	mu                sync.Mutex
	createSessionErr  error
	rotateErr         error
	setVerifiedErr    error
	getUserErr        error
	getSessionErr     error
	users             map[uuid.UUID]authmodels.User
	byEmail           map[string]uuid.UUID
	sessions          map[uuid.UUID]authmodels.Session
	identities        map[string]authmodels.Identity
	registerErr       error
	credErr           error
	createIdentErr    error
	oauthConflictOnce bool
}

func newFakeStore() *fakeStore {
	return &fakeStore{
		users:      map[uuid.UUID]authmodels.User{},
		byEmail:    map[string]uuid.UUID{},
		sessions:   map[uuid.UUID]authmodels.Session{},
		identities: map[string]authmodels.Identity{},
	}
}

func identityKey(provider authmodels.Provider, account string) string {
	return string(provider) + "|" + account
}

func (f *fakeStore) GetUserByID(_ context.Context, id uuid.UUID) (authmodels.User, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.getUserErr != nil {
		return authmodels.User{}, f.getUserErr
	}
	user, ok := f.users[id]
	if !ok {
		return authmodels.User{}, models.ErrNotFound
	}
	return user, nil
}

func (f *fakeStore) GetUserByEmail(_ context.Context, email string) (authmodels.User, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	id, ok := f.byEmail[email]
	if !ok {
		return authmodels.User{}, models.ErrNotFound
	}
	return f.users[id], nil
}

func (f *fakeStore) GetCredentialsByEmail(_ context.Context, email string) (authmodels.Credentials, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.credErr != nil {
		return authmodels.Credentials{}, f.credErr
	}
	id, ok := f.byEmail[email]
	if !ok {
		return authmodels.Credentials{}, models.ErrNotFound
	}
	user := f.users[id]
	return authmodels.Credentials{UserID: user.ID, PasswordHash: user.PasswordHash.String, TokenVersion: user.TokenVersion}, nil
}

func (f *fakeStore) UpdateUserProfile(_ context.Context, id uuid.UUID, name, firstName, lastName, image string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	user, ok := f.users[id]
	if !ok {
		return models.ErrNotFound
	}
	user.Name = sql.NullString{String: name, Valid: name != ""}
	user.FirstName = sql.NullString{String: firstName, Valid: firstName != ""}
	user.LastName = sql.NullString{String: lastName, Valid: lastName != ""}
	user.Image = sql.NullString{String: image, Valid: image != ""}
	f.users[id] = user
	return nil
}

func (f *fakeStore) SetEmailVerified(_ context.Context, id uuid.UUID, at time.Time) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.setVerifiedErr != nil {
		return f.setVerifiedErr
	}
	user, ok := f.users[id]
	if !ok {
		return models.ErrNotFound
	}
	user.EmailVerifiedAt = sql.NullTime{Time: at, Valid: true}
	f.users[id] = user
	return nil
}

func (f *fakeStore) DeleteUser(_ context.Context, id uuid.UUID) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	user, ok := f.users[id]
	if !ok {
		return models.ErrNotFound
	}
	delete(f.users, id)
	delete(f.byEmail, user.Email)
	return nil
}

func (f *fakeStore) RegisterUser(_ context.Context, user authmodels.User, session authmodels.Session, _ uuid.UUID) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.registerErr != nil {
		return f.registerErr
	}
	if _, exists := f.byEmail[user.Email]; exists {
		return models.ErrConflict
	}
	f.users[user.ID] = user
	f.byEmail[user.Email] = user.ID
	f.sessions[session.ID] = session
	return nil
}

func (f *fakeStore) RegisterOAuthUser(_ context.Context, user authmodels.User, session authmodels.Session, identityID uuid.UUID, _ time.Time, provider authmodels.Provider, accountID string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.oauthConflictOnce {
		f.oauthConflictOnce = false
		f.identities[identityKey(provider, accountID)] = authmodels.Identity{
			ID: identityID, UserID: user.ID, Provider: provider, ProviderAccountID: accountID,
			ProviderEmail: sql.NullString{String: user.Email, Valid: true},
		}
		f.users[user.ID] = user
		f.byEmail[user.Email] = user.ID
		return models.ErrConflict
	}
	if f.registerErr != nil {
		return f.registerErr
	}
	f.users[user.ID] = user
	f.byEmail[user.Email] = user.ID
	f.sessions[session.ID] = session
	f.identities[identityKey(provider, accountID)] = authmodels.Identity{
		ID: identityID, UserID: user.ID, Provider: provider, ProviderAccountID: accountID,
		ProviderEmail: sql.NullString{String: user.Email, Valid: true},
	}
	return nil
}

func (f *fakeStore) CreateSession(_ context.Context, session authmodels.Session) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.createSessionErr != nil {
		return f.createSessionErr
	}
	f.sessions[session.ID] = session
	return nil
}

func (f *fakeStore) GetSessionByID(_ context.Context, id uuid.UUID) (authmodels.SessionLookup, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.getSessionErr != nil {
		return authmodels.SessionLookup{}, f.getSessionErr
	}
	session, ok := f.sessions[id]
	if !ok {
		return authmodels.SessionLookup{}, models.ErrNotFound
	}
	user := f.users[session.UserID]
	return authmodels.SessionLookup{Session: session, TokenVersion: user.TokenVersion}, nil
}

func (f *fakeStore) RotateSession(_ context.Context, id uuid.UUID, newHash []byte, expectedVersion int, newExpiresAt time.Time) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.rotateErr != nil {
		return f.rotateErr
	}
	session, ok := f.sessions[id]
	if !ok {
		return models.ErrInvalidToken
	}
	user := f.users[session.UserID]
	if user.TokenVersion != expectedVersion || session.RevokedAt.Valid || !session.ExpiresAt.After(time.Now()) {
		return models.ErrInvalidToken
	}
	session.TokenHash = newHash
	session.ExpiresAt = newExpiresAt
	f.sessions[id] = session
	return nil
}

func (f *fakeStore) TouchSession(_ context.Context, id uuid.UUID, seenAt time.Time) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	session, ok := f.sessions[id]
	if !ok {
		return false, nil
	}
	session.LastSeenAt = seenAt
	f.sessions[id] = session
	return true, nil
}

func (f *fakeStore) ListSessionsForUser(_ context.Context, userID uuid.UUID) ([]authmodels.SessionSummary, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []authmodels.SessionSummary
	for _, session := range f.sessions {
		if session.UserID == userID {
			out = append(out, authmodels.SessionSummary{ID: session.ID, ExpiresAt: session.ExpiresAt})
		}
	}
	return out, nil
}

func (f *fakeStore) RevokeSession(_ context.Context, id, _ uuid.UUID) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	session, ok := f.sessions[id]
	if !ok {
		return models.ErrNotFound
	}
	session.RevokedAt = sql.NullTime{Time: time.Now(), Valid: true}
	f.sessions[id] = session
	return nil
}

func (f *fakeStore) RevokeAllSessionsForUser(_ context.Context, userID uuid.UUID) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	for id, session := range f.sessions {
		if session.UserID == userID {
			session.RevokedAt = sql.NullTime{Time: time.Now(), Valid: true}
			f.sessions[id] = session
		}
	}
	return nil
}

func (f *fakeStore) CleanupExpiredSessions(_ context.Context, _ int) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	deleted := 0
	for id, session := range f.sessions {
		if !session.ExpiresAt.After(time.Now()) {
			delete(f.sessions, id)
			deleted++
		}
	}
	return deleted, nil
}

func (f *fakeStore) CreateAuthIdentity(_ context.Context, identity authmodels.Identity) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.createIdentErr != nil {
		return f.createIdentErr
	}
	key := identityKey(identity.Provider, identity.ProviderAccountID)
	if _, exists := f.identities[key]; exists {
		return models.ErrConflict
	}
	f.identities[key] = identity
	return nil
}

func (f *fakeStore) GetAuthIdentity(_ context.Context, provider authmodels.Provider, accountID string) (authmodels.Identity, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	identity, ok := f.identities[identityKey(provider, accountID)]
	if !ok {
		return authmodels.Identity{}, models.ErrNotFound
	}
	return identity, nil
}

func (f *fakeStore) ListAuthIdentitiesForUser(_ context.Context, userID uuid.UUID) ([]authmodels.Identity, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []authmodels.Identity
	for _, identity := range f.identities {
		if identity.UserID == userID {
			out = append(out, identity)
		}
	}
	return out, nil
}

func (f *fakeStore) UpdateAuthIdentityEmail(_ context.Context, id uuid.UUID, email string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	for key, identity := range f.identities {
		if identity.ID == id {
			identity.ProviderEmail = sql.NullString{String: email, Valid: true}
			f.identities[key] = identity
			return nil
		}
	}
	return models.ErrNotFound
}

func (f *fakeStore) DeleteAuthIdentity(_ context.Context, id uuid.UUID) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	for key, identity := range f.identities {
		if identity.ID == id {
			delete(f.identities, key)
			return nil
		}
	}
	return models.ErrNotFound
}

type fakeInvalidator struct{ calls int }

func (f *fakeInvalidator) Invalidate(context.Context, uuid.UUID) error { f.calls++; return nil }

type fakeVerifier struct {
	profile authmodels.OAuthProfile
	err     error
}

func (f fakeVerifier) Verify(context.Context, authmodels.Provider, string) (authmodels.OAuthProfile, error) {
	return f.profile, f.err
}

func newServices(t *testing.T, store *fakeStore) (*authsvc.AuthService, *authsvc.UserService) {
	t.Helper()
	_, key, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatalf("GenerateKey: %v", err)
	}
	issuer, err := token.NewAccessIssuer(key, 15*time.Minute)
	if err != nil {
		t.Fatalf("NewAccessIssuer: %v", err)
	}
	refresh, err := token.NewRefreshTokens(time.Hour)
	if err != nil {
		t.Fatalf("NewRefreshTokens: %v", err)
	}
	policy := lock.NewPolicy(time.Minute)
	authService := authsvc.NewAuthService(store, store, password.New(), issuer, refresh, 15*time.Minute, lock.Null{}, policy, geo.Null{})
	userService := authsvc.NewUserService(store, store, &fakeInvalidator{})
	return authService, userService
}

func clientInfo() authmodels.ClientInfo {
	return authmodels.ClientInfo{DeviceType: "desktop"}
}

func TestRegisterAndLogin(t *testing.T) {
	store := newFakeStore()
	authService, _ := newServices(t, store)
	ctx := context.Background()

	session, err := authService.Register(ctx, "  Ada@Example.COM ", "correct-horse-1", "Ada", "Lovelace", clientInfo())
	if err != nil {
		t.Fatalf("Register: %v", err)
	}
	if session.User.Email != "ada@example.com" || session.User.PasswordHash.Valid {
		t.Fatalf("session user = %+v, want normalized email and cleared hash", session.User)
	}

	if _, err := authService.Register(ctx, "ada@example.com", "correct-horse-1", "", "", clientInfo()); !errors.Is(err, models.ErrConflict) {
		t.Fatalf("duplicate Register error = %v, want ErrConflict", err)
	}

	login, err := authService.Login(ctx, "ada@example.com", "correct-horse-1", clientInfo())
	if err != nil {
		t.Fatalf("Login: %v", err)
	}
	if login.SessionID == session.SessionID {
		t.Fatal("Login returned the registration session id")
	}
}

func TestRegisterValidation(t *testing.T) {
	store := newFakeStore()
	authService, _ := newServices(t, store)
	ctx := context.Background()

	cases := []struct {
		name     string
		email    string
		password string
	}{
		{"empty email", "", "password-123"},
		{"empty password", "a@example.com", ""},
		{"overlong password", "a@example.com", strings.Repeat("a", password.MaxPasswordBytes+1)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := authService.Register(ctx, tc.email, tc.password, "", "", clientInfo()); !errors.Is(err, services.ErrInvalidInput) {
				t.Fatalf("Register error = %v, want ErrInvalidInput", err)
			}
		})
	}
}

func TestLoginFailures(t *testing.T) {
	store := newFakeStore()
	authService, _ := newServices(t, store)
	ctx := context.Background()

	if _, err := authService.Register(ctx, "ada@example.com", "correct-horse-1", "", "", clientInfo()); err != nil {
		t.Fatalf("Register: %v", err)
	}

	cases := []struct {
		name     string
		email    string
		password string
	}{
		{"unknown email", "nobody@example.com", "correct-horse-1"},
		{"wrong password", "ada@example.com", "wrong-password"},
		{"empty password", "ada@example.com", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := authService.Login(ctx, tc.email, tc.password, clientInfo()); !errors.Is(err, services.ErrInvalidCredentials) {
				t.Fatalf("Login error = %v, want ErrInvalidCredentials", err)
			}
		})
	}

	// OAuth-only user (no password hash) cannot log in with a password.
	store.mu.Lock()
	for id, user := range store.users {
		user.PasswordHash = sql.NullString{}
		store.users[id] = user
	}
	store.mu.Unlock()
	if _, err := authService.Login(ctx, "ada@example.com", "correct-horse-1", clientInfo()); !errors.Is(err, services.ErrInvalidCredentials) {
		t.Fatalf("passwordless Login error = %v, want ErrInvalidCredentials", err)
	}
}

func TestRefreshRotatesAndRejectsRevoked(t *testing.T) {
	store := newFakeStore()
	authService, userService := newServices(t, store)
	ctx := context.Background()

	registered, err := authService.Register(ctx, "ada@example.com", "correct-horse-1", "", "", clientInfo())
	if err != nil {
		t.Fatalf("Register: %v", err)
	}
	oldHash := append([]byte(nil), store.sessions[registered.SessionID].TokenHash...)

	access, err := authService.Refresh(ctx, registered.SessionID)
	if err != nil {
		t.Fatalf("Refresh: %v", err)
	}
	if access.Value == "" || access.ExpiresIn != 15*time.Minute {
		t.Fatalf("access = %+v", access)
	}
	if string(store.sessions[registered.SessionID].TokenHash) == string(oldHash) {
		t.Fatal("Refresh did not rotate the session hash")
	}

	if err := userService.Logout(ctx, registered.User.ID, registered.SessionID); err != nil {
		t.Fatalf("Logout: %v", err)
	}
	if _, err := authService.Refresh(ctx, registered.SessionID); !errors.Is(err, models.ErrInvalidToken) {
		t.Fatalf("Refresh revoked error = %v, want ErrInvalidToken", err)
	}
	if _, err := authService.Refresh(ctx, uuid.New()); err == nil {
		t.Fatal("Refresh unknown session succeeded, want error")
	}
}

func TestUserServiceFlows(t *testing.T) {
	store := newFakeStore()
	authService, userService := newServices(t, store)
	ctx := context.Background()

	registered, err := authService.Register(ctx, "ada@example.com", "correct-horse-1", "", "", clientInfo())
	if err != nil {
		t.Fatalf("Register: %v", err)
	}
	userID := registered.User.ID

	me, err := userService.GetMe(ctx, userID)
	if err != nil || me.Email != "ada@example.com" {
		t.Fatalf("GetMe = (%+v, %v)", me, err)
	}

	sessions, err := userService.ListSessions(ctx, userID)
	if err != nil || len(sessions) != 1 {
		t.Fatalf("ListSessions = (%+v, %v), want 1", sessions, err)
	}

	if _, err := userService.Cleanup(ctx, 0); !errors.Is(err, services.ErrInvalidInput) {
		t.Fatalf("Cleanup(0) error = %v, want ErrInvalidInput", err)
	}
	if _, err := userService.Cleanup(ctx, 10001); !errors.Is(err, services.ErrInvalidInput) {
		t.Fatalf("Cleanup(10001) error = %v, want ErrInvalidInput", err)
	}
	if deleted, err := userService.Cleanup(ctx, 10); err != nil || deleted != 0 {
		t.Fatalf("Cleanup = (%d, %v), want 0 live sessions deleted", deleted, err)
	}

	if err := userService.LogoutAll(ctx, userID); err != nil {
		t.Fatalf("LogoutAll: %v", err)
	}
	if _, err := authService.Refresh(ctx, registered.SessionID); !errors.Is(err, models.ErrInvalidToken) {
		t.Fatalf("Refresh after LogoutAll error = %v, want ErrInvalidToken", err)
	}
}

func TestOAuthSignInFlows(t *testing.T) {
	ctx := context.Background()
	profile := authmodels.OAuthProfile{
		Provider: authmodels.ProviderGoogle, ProviderAccountID: "google-1",
		Email: "Grace@Example.com", EmailVerified: true,
		FirstName: "Grace", LastName: "Hopper", Name: "Grace Hopper",
	}

	newOAuth := func(t *testing.T, store *fakeStore, verifier fakeVerifier) *authsvc.OAuthService {
		t.Helper()
		refresh, err := token.NewRefreshTokens(time.Hour)
		if err != nil {
			t.Fatalf("NewRefreshTokens: %v", err)
		}
		return authsvc.NewOAuthService(store, store, store, verifier, refresh, geo.Null{})
	}

	t.Run("registers a new user", func(t *testing.T) {
		store := newFakeStore()
		svc := newOAuth(t, store, fakeVerifier{profile: profile})
		session, err := svc.SignIn(ctx, authmodels.ProviderGoogle, "token", clientInfo())
		if err != nil {
			t.Fatalf("SignIn: %v", err)
		}
		if session.User.Email != "grace@example.com" || !session.User.EmailVerifiedAt.Valid {
			t.Fatalf("session user = %+v", session.User)
		}
		if _, ok := store.identities["google|google-1"]; !ok {
			t.Fatal("identity was not stored")
		}
	})

	t.Run("returning linked user", func(t *testing.T) {
		store := newFakeStore()
		svc := newOAuth(t, store, fakeVerifier{profile: profile})
		if _, err := svc.SignIn(ctx, authmodels.ProviderGoogle, "token", clientInfo()); err != nil {
			t.Fatalf("first SignIn: %v", err)
		}
		usersBefore := len(store.users)
		session, err := svc.SignIn(ctx, authmodels.ProviderGoogle, "token", clientInfo())
		if err != nil {
			t.Fatalf("second SignIn: %v", err)
		}
		if len(store.users) != usersBefore {
			t.Fatalf("second SignIn created a duplicate user: %d -> %d", usersBefore, len(store.users))
		}
		_ = session
	})

	t.Run("links by email and verifies it", func(t *testing.T) {
		store := newFakeStore()
		authService, _ := newServices(t, store)
		if _, err := authService.Register(ctx, "grace@example.com", "correct-horse-1", "", "", clientInfo()); err != nil {
			t.Fatalf("Register: %v", err)
		}
		svc := newOAuth(t, store, fakeVerifier{profile: profile})
		session, err := svc.SignIn(ctx, authmodels.ProviderGoogle, "token", clientInfo())
		if err != nil {
			t.Fatalf("SignIn link: %v", err)
		}
		if !session.User.EmailVerifiedAt.Valid {
			t.Fatal("linked user email was not marked verified")
		}
		if _, ok := store.identities["google|google-1"]; !ok {
			t.Fatal("identity was not linked")
		}
	})

	t.Run("provider linked conflict", func(t *testing.T) {
		store := newFakeStore()
		authService, _ := newServices(t, store)
		if _, err := authService.Register(ctx, "grace@example.com", "correct-horse-1", "", "", clientInfo()); err != nil {
			t.Fatalf("Register: %v", err)
		}
		store.createIdentErr = models.ErrConflict
		svc := newOAuth(t, store, fakeVerifier{profile: profile})
		if _, err := svc.SignIn(ctx, authmodels.ProviderGoogle, "token", clientInfo()); !errors.Is(err, services.ErrOAuthProviderLinked) {
			t.Fatalf("SignIn error = %v, want ErrOAuthProviderLinked", err)
		}
	})

	t.Run("registration race falls back to identity", func(t *testing.T) {
		store := newFakeStore()
		store.oauthConflictOnce = true
		svc := newOAuth(t, store, fakeVerifier{profile: profile})
		session, err := svc.SignIn(ctx, authmodels.ProviderGoogle, "token", clientInfo())
		if err != nil {
			t.Fatalf("SignIn race: %v", err)
		}
		if session.SessionID == uuid.Nil {
			t.Fatal("race fallback returned empty session")
		}
	})

	t.Run("verifier failure and validation", func(t *testing.T) {
		store := newFakeStore()
		failing := newOAuth(t, store, fakeVerifier{err: errors.New("google down")})
		if _, err := failing.SignIn(ctx, authmodels.ProviderGoogle, "token", clientInfo()); !errors.Is(err, services.ErrOAuthVerification) {
			t.Fatalf("verifier failure error = %v, want ErrOAuthVerification", err)
		}

		svc := newOAuth(t, store, fakeVerifier{profile: profile})
		if _, err := svc.SignIn(ctx, authmodels.ProviderCredential, "token", clientInfo()); !errors.Is(err, services.ErrInvalidInput) {
			t.Fatalf("credential provider error = %v, want ErrInvalidInput", err)
		}
		if _, err := svc.SignIn(ctx, authmodels.ProviderGoogle, "  ", clientInfo()); !errors.Is(err, services.ErrInvalidInput) {
			t.Fatalf("blank credential error = %v, want ErrInvalidInput", err)
		}

		unverified := profile
		unverified.EmailVerified = false
		svc = newOAuth(t, store, fakeVerifier{profile: unverified})
		if _, err := svc.SignIn(ctx, authmodels.ProviderGoogle, "token", clientInfo()); !errors.Is(err, services.ErrOAuthEmailUnverified) {
			t.Fatalf("unverified error = %v, want ErrOAuthEmailUnverified", err)
		}

		blankSubject := profile
		blankSubject.ProviderAccountID = ""
		svc = newOAuth(t, store, fakeVerifier{profile: blankSubject})
		if _, err := svc.SignIn(ctx, authmodels.ProviderGoogle, "token", clientInfo()); !errors.Is(err, services.ErrInvalidInput) {
			t.Fatalf("blank subject error = %v, want ErrInvalidInput", err)
		}
	})
}

type failingLocker struct{ err error }

func (l failingLocker) Acquire(context.Context, string, time.Duration) (string, error) {
	return "", l.err
}

func (l failingLocker) Release(context.Context, string, string) error { return nil }

type errLocator struct{}

func (errLocator) Locate(context.Context, netip.Addr) (geo.Location, error) {
	return geo.Location{}, errors.New("geo down")
}

func TestServiceErrorBranches(t *testing.T) {
	ctx := context.Background()

	t.Run("register repo error propagates", func(t *testing.T) {
		store := newFakeStore()
		boom := errors.New("insert failed")
		store.registerErr = boom
		authService, _ := newServices(t, store)
		_, err := authService.Register(ctx, "ada@example.com", "correct-horse-1", "", "", clientInfo())
		if !errors.Is(err, boom) {
			t.Fatalf("Register error = %v, want boom", err)
		}
	})

	t.Run("login credentials generic error propagates", func(t *testing.T) {
		store := newFakeStore()
		boom := errors.New("db down")
		store.credErr = boom
		authService, _ := newServices(t, store)
		_, err := authService.Login(ctx, "ada@example.com", "correct-horse-1", clientInfo())
		if !errors.Is(err, boom) {
			t.Fatalf("Login error = %v, want boom (not ErrInvalidCredentials)", err)
		}
	})

	t.Run("refresh falls back when locker unavailable", func(t *testing.T) {
		store := newFakeStore()
		authService, _ := newServices(t, store)
		registered, err := authService.Register(ctx, "ada@example.com", "correct-horse-1", "", "", clientInfo())
		if err != nil {
			t.Fatalf("Register: %v", err)
		}

		_, key, err := ed25519.GenerateKey(nil)
		if err != nil {
			t.Fatalf("GenerateKey: %v", err)
		}
		issuer, err := token.NewAccessIssuer(key, 15*time.Minute)
		if err != nil {
			t.Fatalf("NewAccessIssuer: %v", err)
		}
		refresh, err := token.NewRefreshTokens(time.Hour)
		if err != nil {
			t.Fatalf("NewRefreshTokens: %v", err)
		}
		fallbackService := authsvc.NewAuthService(store, store, password.New(), issuer, refresh, 15*time.Minute, failingLocker{err: errors.New("lock down")}, lock.NewPolicy(time.Minute), geo.Null{})

		access, err := fallbackService.Refresh(ctx, registered.SessionID)
		if err != nil || access.Value == "" {
			t.Fatalf("Refresh with failing locker = (%+v, %v), want success via unlocked fallback", access, err)
		}
	})

	t.Run("refresh expired session rejected", func(t *testing.T) {
		store := newFakeStore()
		authService, _ := newServices(t, store)
		registered, err := authService.Register(ctx, "ada@example.com", "correct-horse-1", "", "", clientInfo())
		if err != nil {
			t.Fatalf("Register: %v", err)
		}
		store.mu.Lock()
		session := store.sessions[registered.SessionID]
		session.ExpiresAt = time.Now().Add(-time.Hour)
		store.sessions[registered.SessionID] = session
		store.mu.Unlock()

		if _, err := authService.Refresh(ctx, registered.SessionID); !errors.Is(err, models.ErrInvalidToken) {
			t.Fatalf("Refresh expired error = %v, want ErrInvalidToken", err)
		}
	})

	t.Run("geo locator failure does not block register", func(t *testing.T) {
		store := newFakeStore()
		_, key, err := ed25519.GenerateKey(nil)
		if err != nil {
			t.Fatalf("GenerateKey: %v", err)
		}
		issuer, err := token.NewAccessIssuer(key, 15*time.Minute)
		if err != nil {
			t.Fatalf("NewAccessIssuer: %v", err)
		}
		refresh, err := token.NewRefreshTokens(time.Hour)
		if err != nil {
			t.Fatalf("NewRefreshTokens: %v", err)
		}
		authService := authsvc.NewAuthService(store, store, password.New(), issuer, refresh, 15*time.Minute, lock.Null{}, lock.NewPolicy(time.Minute), errLocator{})

		session, err := authService.Register(ctx, "ada@example.com", "correct-horse-1", "", "", clientInfo())
		if err != nil {
			t.Fatalf("Register with failing locator: %v", err)
		}
		if session.SessionID == uuid.Nil {
			t.Fatal("empty session id")
		}
	})
}

type failingHasher struct{ err error }

func (f failingHasher) Hash(string) (string, error) { return "", f.err }

func (f failingHasher) Verify(string, string) (bool, error) { return false, f.err }

type failingIssuer struct{ err error }

func (f failingIssuer) Issue(uuid.UUID, int) (string, time.Time, error) {
	return "", time.Time{}, f.err
}

func TestAuthServiceErrorBranches(t *testing.T) {
	ctx := context.Background()
	boom := errors.New("boom")

	t.Run("register hasher error", func(t *testing.T) {
		store := newFakeStore()
		_, key, err := ed25519.GenerateKey(nil)
		if err != nil {
			t.Fatalf("GenerateKey: %v", err)
		}
		issuer, err := token.NewAccessIssuer(key, time.Minute)
		if err != nil {
			t.Fatalf("NewAccessIssuer: %v", err)
		}
		refresh, err := token.NewRefreshTokens(time.Hour)
		if err != nil {
			t.Fatalf("NewRefreshTokens: %v", err)
		}
		svc := authsvc.NewAuthService(store, store, failingHasher{err: boom}, issuer, refresh, time.Minute, lock.Null{}, lock.NewPolicy(time.Minute), geo.Null{})
		if _, err := svc.Register(ctx, "ada@example.com", "correct-horse-1", "", "", clientInfo()); !errors.Is(err, boom) {
			t.Fatalf("Register error = %v, want boom", err)
		}
	})

	t.Run("refresh issuer error", func(t *testing.T) {
		store := newFakeStore()
		authService, _ := newServices(t, store)
		registered, err := authService.Register(ctx, "ada@example.com", "correct-horse-1", "", "", clientInfo())
		if err != nil {
			t.Fatalf("Register: %v", err)
		}
		refresh, err := token.NewRefreshTokens(time.Hour)
		if err != nil {
			t.Fatalf("NewRefreshTokens: %v", err)
		}
		svc := authsvc.NewAuthService(store, store, password.New(), failingIssuer{err: boom}, refresh, time.Minute, lock.Null{}, lock.NewPolicy(time.Minute), geo.Null{})
		if _, err := svc.Refresh(ctx, registered.SessionID); !errors.Is(err, boom) {
			t.Fatalf("Refresh error = %v, want boom", err)
		}
	})

	t.Run("login user fetch error", func(t *testing.T) {
		store := newFakeStore()
		authService, _ := newServices(t, store)
		if _, err := authService.Register(ctx, "ada@example.com", "correct-horse-1", "", "", clientInfo()); err != nil {
			t.Fatalf("Register: %v", err)
		}
		store.getUserErr = boom
		if _, err := authService.Login(ctx, "ada@example.com", "correct-horse-1", clientInfo()); !errors.Is(err, boom) {
			t.Fatalf("Login error = %v, want boom", err)
		}
	})
}

func TestAuthServiceRemainingErrorBranches(t *testing.T) {
	ctx := context.Background()
	boom := errors.New("boom")

	t.Run("login session create failure", func(t *testing.T) {
		store := newFakeStore()
		authService, _ := newServices(t, store)
		if _, err := authService.Register(ctx, "ada@example.com", "correct-horse-1", "", "", clientInfo()); err != nil {
			t.Fatalf("Register: %v", err)
		}
		store.createSessionErr = boom
		if _, err := authService.Login(ctx, "ada@example.com", "correct-horse-1", clientInfo()); !errors.Is(err, boom) {
			t.Fatalf("Login error = %v, want boom", err)
		}
	})

	t.Run("refresh rotate failure", func(t *testing.T) {
		store := newFakeStore()
		authService, _ := newServices(t, store)
		registered, err := authService.Register(ctx, "ada@example.com", "correct-horse-1", "", "", clientInfo())
		if err != nil {
			t.Fatalf("Register: %v", err)
		}
		store.rotateErr = boom
		if _, err := authService.Refresh(ctx, registered.SessionID); !errors.Is(err, boom) {
			t.Fatalf("Refresh error = %v, want boom", err)
		}
	})

	t.Run("oauth link verify failure", func(t *testing.T) {
		store := newFakeStore()
		authService, _ := newServices(t, store)
		if _, err := authService.Register(ctx, "grace@example.com", "correct-horse-1", "", "", clientInfo()); err != nil {
			t.Fatalf("Register: %v", err)
		}
		store.setVerifiedErr = boom
		refresh, err := token.NewRefreshTokens(time.Hour)
		if err != nil {
			t.Fatalf("NewRefreshTokens: %v", err)
		}
		verifier := fakeVerifier{profile: authmodels.OAuthProfile{
			Provider: authmodels.ProviderGoogle, ProviderAccountID: "g-1",
			Email: "grace@example.com", EmailVerified: true,
		}}
		svc := authsvc.NewOAuthService(store, store, store, verifier, refresh, geo.Null{})
		if _, err := svc.SignIn(ctx, authmodels.ProviderGoogle, "tok", clientInfo()); !errors.Is(err, boom) {
			t.Fatalf("SignIn error = %v, want boom", err)
		}
	})

	t.Run("oauth identity user fetch failure", func(t *testing.T) {
		store := newFakeStore()
		authService, _ := newServices(t, store)
		if _, err := authService.Register(ctx, "grace@example.com", "correct-horse-1", "", "", clientInfo()); err != nil {
			t.Fatalf("Register: %v", err)
		}
		refresh, err := token.NewRefreshTokens(time.Hour)
		if err != nil {
			t.Fatalf("NewRefreshTokens: %v", err)
		}
		profile := authmodels.OAuthProfile{
			Provider: authmodels.ProviderGoogle, ProviderAccountID: "g-1",
			Email: "grace@example.com", EmailVerified: true,
		}
		svc := authsvc.NewOAuthService(store, store, store, fakeVerifier{profile: profile}, refresh, geo.Null{})
		if _, err := svc.SignIn(ctx, authmodels.ProviderGoogle, "tok", clientInfo()); err != nil {
			t.Fatalf("link SignIn: %v", err)
		}
		store.getUserErr = boom
		if _, err := svc.SignIn(ctx, authmodels.ProviderGoogle, "tok", clientInfo()); !errors.Is(err, boom) {
			t.Fatalf("returning SignIn error = %v, want boom", err)
		}
	})
}

type verifyFailHasher struct{ err error }

func (f verifyFailHasher) Hash(password string) (string, error) { return "hash", nil }

func (f verifyFailHasher) Verify(string, string) (bool, error) {
	return false, f.err
}

func TestAuthServiceMoreErrorBranches(t *testing.T) {
	ctx := context.Background()
	boom := errors.New("boom")

	t.Run("login verify error propagates", func(t *testing.T) {
		store := newFakeStore()
		authService, _ := newServices(t, store)
		if _, err := authService.Register(ctx, "ada@example.com", "correct-horse-1", "", "", clientInfo()); err != nil {
			t.Fatalf("Register: %v", err)
		}
		_, key, err := ed25519.GenerateKey(nil)
		if err != nil {
			t.Fatalf("GenerateKey: %v", err)
		}
		issuer, err := token.NewAccessIssuer(key, time.Minute)
		if err != nil {
			t.Fatalf("NewAccessIssuer: %v", err)
		}
		refresh, err := token.NewRefreshTokens(time.Hour)
		if err != nil {
			t.Fatalf("NewRefreshTokens: %v", err)
		}
		svc := authsvc.NewAuthService(store, store, verifyFailHasher{err: boom}, issuer, refresh, time.Minute, lock.Null{}, lock.NewPolicy(time.Minute), geo.Null{})
		if _, err := svc.Login(ctx, "ada@example.com", "correct-horse-1", clientInfo()); !errors.Is(err, boom) {
			t.Fatalf("Login verify error = %v, want boom", err)
		}
	})

	t.Run("refresh session lookup generic error", func(t *testing.T) {
		store := newFakeStore()
		authService, _ := newServices(t, store)
		registered, err := authService.Register(ctx, "ada@example.com", "correct-horse-1", "", "", clientInfo())
		if err != nil {
			t.Fatalf("Register: %v", err)
		}
		store.getSessionErr = boom
		if _, err := authService.Refresh(ctx, registered.SessionID); !errors.Is(err, boom) {
			t.Fatalf("Refresh error = %v, want boom", err)
		}
	})

	t.Run("oauth register generic error", func(t *testing.T) {
		store := newFakeStore()
		store.registerErr = boom
		refresh, err := token.NewRefreshTokens(time.Hour)
		if err != nil {
			t.Fatalf("NewRefreshTokens: %v", err)
		}
		verifier := fakeVerifier{profile: authmodels.OAuthProfile{
			Provider: authmodels.ProviderGoogle, ProviderAccountID: "g-9",
			Email: "new@example.com", EmailVerified: true,
		}}
		svc := authsvc.NewOAuthService(store, store, store, verifier, refresh, nil)
		if _, err := svc.SignIn(ctx, authmodels.ProviderGoogle, "tok", clientInfo()); !errors.Is(err, boom) {
			t.Fatalf("SignIn register error = %v, want boom", err)
		}
	})
}
