package driver_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/driver"
)

func TestExecRunnerContextCancelReturnsCtxError(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, err := driver.ExecRunner{}.Run(ctx, "sleep", []string{"5"}, nil)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("err = %v, want deadline exceeded", err)
	}
	if elapsed := time.Since(start); elapsed > 3*time.Second {
		t.Errorf("cancel took %v, want prompt kill", elapsed)
	}
}

func TestExecRunnerDoesNotLeakShellSecrets(t *testing.T) {
	t.Setenv("ORBIT_MFA_TOKEN", "123456")
	t.Setenv("GH_TOKEN", "gh-secret")
	result, err := driver.ExecRunner{}.Run(context.Background(), "sh", []string{"-c", `printf "%s|%s" "${ORBIT_MFA_TOKEN:-unset}" "${GH_TOKEN:-unset}"`}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(result.Stdout); got != "unset|unset" {
		t.Errorf("child env leaked secrets: %q", got)
	}
}

func TestExecRunnerOverlayEmptyUnsets(t *testing.T) {
	t.Setenv("AWS_PROFILE", "leaked-profile")
	result, err := driver.ExecRunner{}.Run(context.Background(), "sh", []string{"-c", `printf "%s" "${AWS_PROFILE:-unset}"`}, map[string]string{"AWS_PROFILE": ""})
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(result.Stdout); got != "unset" {
		t.Errorf("overlay empty should unset, got %q", got)
	}
}

func TestExecRunnerOverlayWinsOverBase(t *testing.T) {
	t.Setenv("AWS_PROFILE", "base-profile")
	result, err := driver.ExecRunner{}.Run(context.Background(), "sh", []string{"-c", `printf "%s" "$AWS_PROFILE"`}, map[string]string{"AWS_PROFILE": "overlay-profile"})
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(result.Stdout); got != "overlay-profile" {
		t.Errorf("overlay should win, got %q", got)
	}
}
