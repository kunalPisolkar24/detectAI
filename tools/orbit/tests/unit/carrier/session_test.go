package carrier_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/carrier"
)

const testRole = "arn:aws:iam::123456789012:role/detectai-chats-seeder"

func TestCacheRoundTrip(t *testing.T) {
	cache := carrier.Cache{Dir: filepath.Join(t.TempDir(), "sessions")}
	session := validSession(testRole)
	if err := cache.Save(session); err != nil {
		t.Fatal(err)
	}

	got, ok := cache.Load(testRole)
	if !ok {
		t.Fatal("session was not cached")
	}
	if got.AccessKeyID != session.AccessKeyID || got.SessionToken != session.SessionToken {
		t.Errorf("session = %+v", got)
	}
}

func TestCacheRejectsWrongRole(t *testing.T) {
	cache := carrier.Cache{Dir: t.TempDir()}
	if err := cache.Save(validSession(testRole)); err != nil {
		t.Fatal(err)
	}
	if _, ok := cache.Load("arn:aws:iam::123456789012:role/other"); ok {
		t.Error("session for another role was returned")
	}
}

func TestCacheRejectsExpiredAndNearExpiry(t *testing.T) {
	for _, tc := range []struct {
		name    string
		expires time.Time
	}{
		{"expired", time.Now().UTC().Add(-time.Minute)},
		{"inside renewal margin", time.Now().UTC().Add(9 * time.Minute)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cache := carrier.Cache{Dir: t.TempDir()}
			session := validSession(testRole)
			session.ExpiresAt = tc.expires
			if err := cache.Save(session); err == nil {
				t.Fatal("saving an expired/near-expiry session should fail")
			}
			if _, ok := cache.Load(testRole); ok {
				t.Error("stale session was returned")
			}
		})
	}
}

func TestCacheRejectsIncompleteAndCorrupt(t *testing.T) {
	cache := carrier.Cache{Dir: t.TempDir()}
	incomplete := validSession(testRole)
	incomplete.AccessKeyID = ""
	if err := cache.Save(incomplete); err == nil {
		t.Error("saving an incomplete session should fail")
	}

	files, err := os.ReadDir(cache.Dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 0 {
		t.Errorf("incomplete session was written: %v", files)
	}

	session := validSession(testRole)
	if err := cache.Save(session); err != nil {
		t.Fatal(err)
	}
	files, err = os.ReadDir(cache.Dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cache.Dir, files[0].Name()), []byte("not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, ok := cache.Load(testRole); ok {
		t.Error("corrupt session was returned")
	}
}

func TestCacheClear(t *testing.T) {
	cache := carrier.Cache{Dir: t.TempDir()}
	if err := cache.Save(validSession(testRole)); err != nil {
		t.Fatal(err)
	}
	if err := cache.Clear(testRole); err != nil {
		t.Fatal(err)
	}
	if _, ok := cache.Load(testRole); ok {
		t.Error("session should be gone after clear")
	}
	if err := cache.Clear(testRole); err != nil {
		t.Errorf("clearing a missing session should be a no-op: %v", err)
	}
}

func TestCacheFilePermissions(t *testing.T) {
	cache := carrier.Cache{Dir: t.TempDir()}
	if err := cache.Save(validSession(testRole)); err != nil {
		t.Fatal(err)
	}
	files, err := os.ReadDir(cache.Dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 1 {
		t.Fatalf("cache files = %d, want 1", len(files))
	}
	info, err := files[0].Info()
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Errorf("file permissions = %o, want 600", info.Mode().Perm())
	}
}
