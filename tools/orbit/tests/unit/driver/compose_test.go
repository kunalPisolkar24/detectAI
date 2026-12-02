package driver_test

import (
	"context"
	"strings"
	"testing"

	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/driver"
	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/manifest"
)

func TestComposeVerbs(t *testing.T) {
	for _, tc := range []struct {
		verb string
		call func(driver.ComposeDriver, context.Context, manifest.Component) (driver.Result, error)
		want string
	}{
		{"plan", func(d driver.ComposeDriver, ctx context.Context, c manifest.Component) (driver.Result, error) {
			return d.Plan(ctx, c, nil)
		}, "docker compose -f /repo/services/chats/compose.yml config"},
		{"apply", func(d driver.ComposeDriver, ctx context.Context, c manifest.Component) (driver.Result, error) {
			return d.Apply(ctx, c, nil)
		}, "docker compose -f /repo/services/chats/compose.yml up -d"},
		{"destroy", func(d driver.ComposeDriver, ctx context.Context, c manifest.Component) (driver.Result, error) {
			return d.Destroy(ctx, c, nil)
		}, "docker compose -f /repo/services/chats/compose.yml down"},
	} {
		t.Run(tc.verb, func(t *testing.T) {
			runner := &fakeRunner{}
			d := driver.ComposeDriver{Dir: "/repo", Runner: runner}
			if _, err := tc.call(d, context.Background(), manifest.Component{
				ID: "chats", Compose: "services/chats/compose.yml",
			}); err != nil {
				t.Fatal(err)
			}
			if len(runner.calls) != 1 {
				t.Fatalf("calls = %v", runner.calls)
			}
			if got := strings.Join(append([]string{runner.calls[0].name}, runner.calls[0].args...), " "); got != tc.want {
				t.Errorf("call = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestComposeRequiresFile(t *testing.T) {
	d := driver.ComposeDriver{Runner: &fakeRunner{}}
	_, err := d.Apply(context.Background(), manifest.Component{ID: "chats"}, nil)
	if err == nil || !strings.Contains(err.Error(), "no compose file") {
		t.Fatalf("err = %v", err)
	}
}
