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
		{"apply", func(d driver.ComposeDriver, ctx context.Context, c manifest.Component) (driver.Result, error) {
			return d.Apply(ctx, c, nil, driver.ComponentOptions{})
		}, "docker compose -f /repo/services/chats/compose.yml up -d"},
		{"destroy", func(d driver.ComposeDriver, ctx context.Context, c manifest.Component) (driver.Result, error) {
			return d.Destroy(ctx, c, nil)
		}, "docker compose -f /repo/services/chats/compose.yml down --remove-orphans"},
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

func TestComposeApplyOptions(t *testing.T) {
	for _, tc := range []struct {
		name string
		opts driver.ComponentOptions
		want string
	}{
		{"start selected services", driver.ComponentOptions{Services: []string{"redis", "postgres"}},
			"docker compose -f /repo/compose.yml up -d redis postgres"},
		{"force recreate component", driver.ComponentOptions{ForceRecreate: true},
			"docker compose -f /repo/compose.yml up -d --force-recreate"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			runner := &fakeRunner{}
			d := driver.ComposeDriver{Dir: "/repo", Runner: runner}
			if _, err := d.Apply(context.Background(), manifest.Component{ID: "cache", Compose: "compose.yml"}, nil, tc.opts); err != nil {
				t.Fatal(err)
			}
			got := strings.Join(append([]string{runner.calls[0].name}, runner.calls[0].args...), " ")
			if got != tc.want {
				t.Errorf("call = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestComposeApplyStreamsWhenCallbackSet(t *testing.T) {
	runner := &fakeStreamingRunner{lines: []string{"Image app:latest Building", "#1 [internal] load", "Image app:latest Built"}}
	d := driver.ComposeDriver{Dir: "/repo", Runner: runner}
	var lines []string
	if _, err := d.Apply(context.Background(), manifest.Component{ID: "app", Compose: "compose.yml"}, nil, driver.ComponentOptions{
		OnOutput: func(line string) { lines = append(lines, line) },
	}); err != nil {
		t.Fatal(err)
	}
	if len(runner.calls) != 1 {
		t.Fatalf("calls = %v, want one streamed call", runner.calls)
	}
	if len(lines) != 3 || lines[0] != "Image app:latest Building" || lines[2] != "Image app:latest Built" {
		t.Errorf("streamed lines = %v", lines)
	}
}

func TestComposeApplyFallsBackWhenRunnerCannotStream(t *testing.T) {
	runner := &fakeRunner{}
	d := driver.ComposeDriver{Dir: "/repo", Runner: runner}
	if _, err := d.Apply(context.Background(), manifest.Component{ID: "app", Compose: "compose.yml"}, nil, driver.ComponentOptions{
		OnOutput: func(string) { t.Error("buffered runner should not stream") },
	}); err != nil {
		t.Fatal(err)
	}
	if len(runner.calls) != 1 {
		t.Fatalf("calls = %v, want one buffered call", runner.calls)
	}
}

func TestComposeRequiresFile(t *testing.T) {
	d := driver.ComposeDriver{Runner: &fakeRunner{}}
	if _, err := d.Apply(context.Background(), manifest.Component{ID: "chats"}, nil, driver.ComponentOptions{}); err == nil || !strings.Contains(err.Error(), "no compose file") {
		t.Fatalf("apply err = %v", err)
	}
	if _, err := d.Inspect(context.Background(), manifest.Component{ID: "chats"}, nil); err == nil || !strings.Contains(err.Error(), "no compose file") {
		t.Fatalf("inspect err = %v", err)
	}
}

func TestComposeInspect(t *testing.T) {
	runner := &fakeRunner{results: []driver.Result{
		{Stdout: "redis\npostgres\n"},
		{Stdout: "redis goodhash\n"},
		{Stdout: "postgres goodhash2\n"},
		{Stdout: "{\"ID\":\"id-1\",\"Service\":\"redis\",\"State\":\"running\",\"Health\":\"healthy\"}\n" +
			"{\"ID\":\"id-2\",\"Service\":\"postgres\",\"State\":\"exited\",\"Health\":\"\"}\n"},
		{Stdout: "goodhash\n"},
		{Stdout: "oldhash\n"},
	}}
	d := driver.ComposeDriver{Dir: "/repo", Runner: runner}
	snapshot, err := d.Inspect(context.Background(), manifest.Component{ID: "cache", Compose: "compose.yml"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(snapshot.Services) != 2 || snapshot.Services[0].Name != "redis" || snapshot.Services[0].Hash != "goodhash" {
		t.Fatalf("services = %+v", snapshot.Services)
	}
	if len(snapshot.Actual) != 2 {
		t.Fatalf("actual = %+v", snapshot.Actual)
	}
	if snapshot.Actual[0].State != "running" || snapshot.Actual[0].Health != "healthy" || snapshot.Actual[0].Hash != "goodhash" {
		t.Errorf("redis = %+v", snapshot.Actual[0])
	}
	if snapshot.Actual[1].State != "exited" || snapshot.Actual[1].Hash != "oldhash" {
		t.Errorf("postgres = %+v", snapshot.Actual[1])
	}
	want := []string{
		"docker compose -f /repo/compose.yml config --services",
		"docker compose -f /repo/compose.yml config --hash redis",
		"docker compose -f /repo/compose.yml config --hash postgres",
		"docker compose -f /repo/compose.yml ps --all --format json",
		"docker inspect --format {{index .Config.Labels \"com.docker.compose.config-hash\"}} id-1",
		"docker inspect --format {{index .Config.Labels \"com.docker.compose.config-hash\"}} id-2",
	}
	if len(runner.calls) != len(want) {
		t.Fatalf("calls = %v", runner.calls)
	}
	for i := range want {
		got := strings.Join(append([]string{runner.calls[i].name}, runner.calls[i].args...), " ")
		if got != want[i] {
			t.Errorf("call[%d] = %q, want %q", i, got, want[i])
		}
	}
}

func TestComposeInspectRejectsFailedCall(t *testing.T) {
	runner := &fakeRunner{results: []driver.Result{{Stdout: "redis\n", ExitCode: 1, Stderr: "invalid compose"}}}
	d := driver.ComposeDriver{Runner: runner}
	_, err := d.Inspect(context.Background(), manifest.Component{ID: "cache", Compose: "compose.yml"}, nil)
	if err == nil || !strings.Contains(err.Error(), "invalid compose") {
		t.Fatalf("err = %v", err)
	}
}
