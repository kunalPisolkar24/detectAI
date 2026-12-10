package carrier

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

const renewalMargin = 10 * time.Minute

// maxSessionLifetime bounds a trusted ExpiresAt: sessions are issued for
// at most sessionDuration (12h), so anything far beyond that is forged.
const maxSessionLifetime = 13 * time.Hour

type Session struct {
	RoleARN         string    `json:"role_arn"`
	AccessKeyID     string    `json:"access_key_id"`
	SecretAccessKey string    `json:"secret_access_key"`
	SessionToken    string    `json:"session_token"`
	ExpiresAt       time.Time `json:"expires_at"`
	Principal       string    `json:"principal,omitempty"`
}

type Cache struct {
	Dir string
	// Principal, when set, binds cached sessions to the operator who
	// assumed them: a session recorded under a different principal is
	// not loaded.
	Principal string
}

func (c Cache) Load(roleARN string) (Session, bool) {
	path := c.path(roleARN)
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() {
		return Session{}, false
	}
	if info.Mode().Perm()&0o077 != 0 {
		return Session{}, false
	}
	if stat, ok := info.Sys().(*syscall.Stat_t); ok && int(stat.Uid) != os.Getuid() {
		return Session{}, false
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return Session{}, false
	}
	var session Session
	if err := json.Unmarshal(data, &session); err != nil {
		return Session{}, false
	}
	if session.RoleARN != roleARN {
		return Session{}, false
	}
	if c.Principal != "" && session.Principal != "" && session.Principal != c.Principal {
		return Session{}, false
	}
	if session.AccessKeyID == "" || session.SecretAccessKey == "" || session.SessionToken == "" {
		return Session{}, false
	}
	if time.Until(session.ExpiresAt) <= renewalMargin {
		return Session{}, false
	}
	if time.Until(session.ExpiresAt) > maxSessionLifetime {
		return Session{}, false
	}
	return session, true
}

func (c Cache) Save(session Session) error {
	if session.RoleARN == "" || session.AccessKeyID == "" || session.SecretAccessKey == "" || session.SessionToken == "" {
		return fmt.Errorf("incomplete session for %q", session.RoleARN)
	}
	if time.Until(session.ExpiresAt) <= renewalMargin {
		return fmt.Errorf("session for %q is already expired or within the renewal margin; refusing to cache it", session.RoleARN)
	}
	if session.Principal == "" {
		session.Principal = c.Principal
	}
	if err := os.MkdirAll(c.Dir, 0o700); err != nil {
		return fmt.Errorf("create session cache: %w", err)
	}
	// Tighten a pre-existing cache dir and sweep temp files orphaned by
	// killed saves (they contain full credential triplets).
	if err := os.Chmod(c.Dir, 0o700); err != nil {
		return fmt.Errorf("tighten session cache permissions: %w", err)
	}
	if entries, err := os.ReadDir(c.Dir); err == nil {
		for _, entry := range entries {
			if !strings.HasPrefix(entry.Name(), ".session-") {
				continue
			}
			if info, err := entry.Info(); err == nil && time.Since(info.ModTime()) > time.Hour {
				if err := os.Remove(filepath.Join(c.Dir, entry.Name())); err != nil && !errors.Is(err, os.ErrNotExist) {
					return fmt.Errorf("sweep stale session temp file: %w", err)
				}
			}
		}
	}
	data, err := json.MarshalIndent(session, "", "  ")
	if err != nil {
		return fmt.Errorf("encode session: %w", err)
	}
	target := c.path(session.RoleARN)
	temp, err := os.CreateTemp(c.Dir, ".session-*")
	if err != nil {
		return fmt.Errorf("create session file: %w", err)
	}
	name := temp.Name()
	defer os.Remove(name)
	if err := temp.Chmod(0o600); err != nil {
		temp.Close()
		return fmt.Errorf("set session permissions: %w", err)
	}
	if _, err := temp.Write(append(data, '\n')); err != nil {
		temp.Close()
		return fmt.Errorf("write session: %w", err)
	}
	if err := temp.Close(); err != nil {
		return fmt.Errorf("close session: %w", err)
	}
	if err := os.Rename(name, target); err != nil {
		return fmt.Errorf("cache session: %w", err)
	}
	return nil
}

func (c Cache) Clear(roleARN string) error {
	if err := os.Remove(c.path(roleARN)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("clear cached session: %w", err)
	}
	if entries, err := os.ReadDir(c.Dir); err == nil {
		for _, entry := range entries {
			if strings.HasPrefix(entry.Name(), ".session-") {
				if err := os.Remove(filepath.Join(c.Dir, entry.Name())); err != nil && !errors.Is(err, os.ErrNotExist) {
					return fmt.Errorf("remove session temp file: %w", err)
				}
			}
		}
	}
	return nil
}

func (c Cache) path(roleARN string) string {
	sum := sha256.Sum256([]byte(roleARN))
	return filepath.Join(c.Dir, hex.EncodeToString(sum[:])+".json")
}
