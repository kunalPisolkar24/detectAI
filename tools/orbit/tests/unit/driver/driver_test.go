package driver_test

import (
	"context"
	"os"
	"os/exec"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/driver"
	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/manifest"
)

func TestPlanRunsInitThenPlan(t *testing.T) {
	runner := &fakeRunner{results: []driver.Result{{}, {Stdout: "plan output"}}}
	d := driver.NewTerraform(runner)
	stack := manifest.Stack{Name: "svc", TerraformRoot: "secrets/terraform"}
	env := map[string]string{"TF_VAR_blob": "{}"}

	result, err := d.Plan(context.Background(), stack, driver.Options{Backend: testBackend(), Env: env})
	if err != nil {
		t.Fatal(err)
	}
	if result.Stdout != "plan output" {
		t.Errorf("stdout = %q", result.Stdout)
	}
	if len(runner.calls) != 2 {
		t.Fatalf("calls = %d, want 2", len(runner.calls))
	}
	if runner.calls[0].name != "terraform" || runner.calls[1].name != "terraform" {
		t.Errorf("unexpected command names: %+v", runner.calls)
	}
	assertArgs(t, runner.calls[0].args, []string{
		"-chdir=secrets/terraform", "init", "-reconfigure",
		"-backend-config=bucket=state-bucket",
		"-backend-config=key=svc/terraform.tfstate",
		"-backend-config=region=ap-southeast-2",
		"-backend-config=encrypt=true",
		"-backend-config=use_lockfile=true",
	})
	assertArgs(t, runner.calls[1].args, []string{
		"-chdir=secrets/terraform", "plan", "-input=false",
	})
	if runner.calls[1].env["TF_VAR_blob"] != "{}" {
		t.Errorf("env overlay was not passed through: %+v", runner.calls[1].env)
	}
}

func TestApplyAndDestroyArguments(t *testing.T) {
	stack := manifest.Stack{Name: "svc", TerraformRoot: "infra/terraform"}
	for _, tc := range []struct {
		name string
		run  func(driver.Driver) (driver.Result, error)
		want []string
	}{
		{"apply", func(d driver.Driver) (driver.Result, error) {
			return d.Apply(context.Background(), stack, testOptions())
		}, []string{"-chdir=infra/terraform", "apply", "-input=false", "-auto-approve"}},
		{"destroy", func(d driver.Driver) (driver.Result, error) {
			return d.Destroy(context.Background(), stack, testOptions())
		}, []string{"-chdir=infra/terraform", "destroy", "-input=false", "-auto-approve"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			runner := &fakeRunner{}
			if _, err := tc.run(driver.NewTerraform(runner)); err != nil {
				t.Fatal(err)
			}
			if len(runner.calls) != 2 {
				t.Fatalf("calls = %d, want 2", len(runner.calls))
			}
			assertArgs(t, runner.calls[1].args, tc.want)
		})
	}
}

func TestBackendForUsesProjectBucketName(t *testing.T) {
	if got := driver.BucketName("detectai", "infra", "000000000000"); got != "detectai-infra-tfstate-000000000000" {
		t.Errorf("legacy bucket name changed: %q", got)
	}
	m := &manifest.Manifest{
		Project:  "otherproj",
		Defaults: manifest.Defaults{Region: "ap-southeast-2"},
		Planes: map[string]manifest.PlaneConfig{
			"aws":   {},
			"floci": {Endpoint: "http://localhost:4566"},
		},
	}
	stack := manifest.Stack{Name: "infra", Slug: "infra"}

	aws := driver.BackendFor(m, stack, "aws", "123456789012")
	if aws.Bucket != "otherproj-infra-tfstate-123456789012" || aws.Key != "infra/terraform.tfstate" || aws.Endpoint != "" {
		t.Errorf("aws backend = %+v", aws)
	}
	floci := driver.BackendFor(m, stack, "floci", "000000000000")
	if floci.Bucket != "otherproj-infra-tfstate-000000000000" || floci.Key != "infra/floci/terraform.tfstate" || floci.Endpoint != "http://localhost:4566" {
		t.Errorf("floci backend = %+v", floci)
	}
}

func TestEmulatorBackendFlags(t *testing.T) {
	runner := &fakeRunner{}
	backend := testBackend()
	backend.Endpoint = "http://localhost:4566"
	stack := manifest.Stack{Name: "svc", TerraformRoot: "infra/terraform"}

	if _, err := driver.NewTerraform(runner).Plan(context.Background(), stack, driver.Options{Backend: backend}); err != nil {
		t.Fatal(err)
	}
	args := strings.Join(runner.calls[0].args, "\n")
	for _, want := range []string{
		"-backend-config=encrypt=false",
		"-backend-config=use_path_style=true",
		`-backend-config=endpoints={s3="http://localhost:4566"}`,
	} {
		if !strings.Contains(args, want) {
			t.Errorf("init args do not contain %q: %v", want, runner.calls[0].args)
		}
	}
	if strings.Contains(args, "use_lockfile") {
		t.Errorf("emulator plane should not use a lockfile: %v", runner.calls[0].args)
	}
}

func TestInitFailureStopsBeforeVerb(t *testing.T) {
	runner := &fakeRunner{results: []driver.Result{{ExitCode: 1}}}
	d := driver.NewTerraform(runner)
	stack := manifest.Stack{Name: "svc", TerraformRoot: "infra/terraform"}

	result, err := d.Apply(context.Background(), stack, testOptions())
	if err != nil {
		t.Fatal(err)
	}
	if result.ExitCode != 1 {
		t.Errorf("exit code = %d, want 1", result.ExitCode)
	}
	if len(runner.calls) != 1 {
		t.Errorf("calls = %d, want 1 (the verb must not run)", len(runner.calls))
	}
}

func TestNoTerraformRoot(t *testing.T) {
	runner := &fakeRunner{}
	d := driver.NewTerraform(runner)
	if _, err := d.Plan(context.Background(), manifest.Stack{Name: "svc"}, testOptions()); err != nil {
		t.Fatal(err)
	}
	if got := runner.calls[0].args[0]; got != "init" {
		t.Errorf("first arg = %q, want init", got)
	}
}

func TestTargetsAppearOnlyOnTheVerbCall(t *testing.T) {
	stack := manifest.Stack{Name: "infra", TerraformRoot: "infra/terraform"}
	opts := driver.Options{
		Backend: testBackend(),
		Targets: []string{"module.aurora[0]", "module.queues[0]"},
	}
	for _, tc := range []struct {
		name string
		run  func(driver.Driver) (driver.Result, error)
		verb string
	}{
		{"plan", func(d driver.Driver) (driver.Result, error) {
			return d.Plan(context.Background(), stack, opts)
		}, "plan"},
		{"apply", func(d driver.Driver) (driver.Result, error) {
			return d.Apply(context.Background(), stack, opts)
		}, "apply"},
		{"destroy", func(d driver.Driver) (driver.Result, error) {
			return d.Destroy(context.Background(), stack, opts)
		}, "destroy"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			runner := &fakeRunner{}
			if _, err := tc.run(driver.NewTerraform(runner)); err != nil {
				t.Fatal(err)
			}
			if len(runner.calls) != 2 {
				t.Fatalf("calls = %d, want 2", len(runner.calls))
			}
			for _, arg := range runner.calls[0].args {
				if strings.HasPrefix(arg, "-target=") {
					t.Errorf("init received %q", arg)
				}
			}
			verbCall := strings.Join(runner.calls[1].args, "\n")
			for _, target := range opts.Targets {
				if !strings.Contains(verbCall, "-target="+target) {
					t.Errorf("verb args missing %q: %v", target, runner.calls[1].args)
				}
			}
			if !strings.Contains(verbCall, tc.verb) {
				t.Errorf("verb args missing %q: %v", tc.verb, runner.calls[1].args)
			}
		})
	}
}

func TestNoTargetsMeansNoFlags(t *testing.T) {
	runner := &fakeRunner{}
	stack := manifest.Stack{Name: "infra", TerraformRoot: "infra/terraform"}
	if _, err := driver.NewTerraform(runner).Apply(context.Background(), stack, testOptions()); err != nil {
		t.Fatal(err)
	}
	assertArgs(t, runner.calls[1].args, []string{"-chdir=infra/terraform", "apply", "-input=false", "-auto-approve"})
}

func TestExecRunnerCapturesOutput(t *testing.T) {
	path, err := exec.LookPath("echo")
	if err != nil {
		t.Skip("echo not on PATH")
	}
	result, err := (driver.ExecRunner{}).Run(
		context.Background(), path, []string{"orbit"}, map[string]string{"ORBIT_TEST": "1"},
	)
	if err != nil {
		t.Fatal(err)
	}
	if result.ExitCode != 0 {
		t.Errorf("exit code = %d, want 0", result.ExitCode)
	}
	if strings.TrimSpace(result.Stdout) != "orbit" {
		t.Errorf("stdout = %q, want orbit", result.Stdout)
	}
}

func TestExecRunnerStreamsLines(t *testing.T) {
	path, err := exec.LookPath("sh")
	if err != nil {
		t.Skip("sh not on PATH")
	}
	var lines []string
	result, err := (driver.ExecRunner{}).RunStreaming(
		context.Background(), path,
		[]string{"-c", "printf 'one\\ntwo\\n'; printf 'err\\n' >&2; printf 'tail'; exit 3"},
		nil,
		func(line string) { lines = append(lines, line) },
	)
	if err != nil {
		t.Fatal(err)
	}
	if result.ExitCode != 3 {
		t.Errorf("exit code = %d, want 3", result.ExitCode)
	}
	if result.Stdout != "one\ntwo\ntail" {
		t.Errorf("buffered stdout = %q, want the full output", result.Stdout)
	}
	if result.Stderr != "err\n" {
		t.Errorf("buffered stderr = %q, want err", result.Stderr)
	}
	if len(lines) != 4 {
		t.Fatalf("streamed lines = %v, want 4 lines", lines)
	}
	if lines[3] != "tail" {
		t.Errorf("last line = %q, want the flushed partial line tail", lines[3])
	}
	seen := map[string]bool{}
	for _, line := range lines {
		seen[line] = true
	}
	for _, want := range []string{"one", "two", "err"} {
		if !seen[want] {
			t.Errorf("streamed lines = %v, missing %q", lines, want)
		}
	}
}

func TestTerraformDriverIsolatesDataDirs(t *testing.T) {
	runner := &fakeRunner{results: []driver.Result{{}, {}, {}, {}}}
	d := driver.NewTerraform(runner)
	stack := manifest.Stack{Name: "svc", TerraformRoot: "secrets/terraform"}
	env := map[string]string{"TF_VAR_blob": "{}"}

	for range 2 {
		if _, err := d.Plan(context.Background(), stack, driver.Options{Backend: testBackend(), Env: env}); err != nil {
			t.Fatal(err)
		}
	}
	if len(runner.calls) != 4 {
		t.Fatalf("calls = %d, want 4", len(runner.calls))
	}
	dirs := map[string]bool{}
	for i := 0; i < 4; i += 2 {
		initDir := runner.calls[i].env["TF_DATA_DIR"]
		planDir := runner.calls[i+1].env["TF_DATA_DIR"]
		if initDir == "" || initDir != planDir {
			t.Errorf("call pair %d data dirs = %q/%q, want one shared isolated dir", i, initDir, planDir)
		}
		if _, err := os.Stat(initDir); !os.IsNotExist(err) {
			t.Errorf("data dir %q should be removed after the run (stat err = %v)", initDir, err)
		}
		dirs[initDir] = true
		if cache := runner.calls[i].env["TF_PLUGIN_CACHE_DIR"]; !strings.HasSuffix(cache, "terraform-plugin-cache") {
			t.Errorf("plugin cache dir = %q, want the shared default", cache)
		}
	}
	if len(dirs) != 2 {
		t.Errorf("data dirs = %v, want a distinct dir per run", dirs)
	}
	if _, ok := env["TF_DATA_DIR"]; ok {
		t.Error("caller env map must not be mutated")
	}
}

type gateRunner struct {
	mu        sync.Mutex
	initNow   int
	initMax   int
	verbNow   int
	verbMax   int
	verbSeen  int
	releaseCh chan struct{}
	released  bool
}

func (g *gateRunner) Run(_ context.Context, _ string, args []string, _ map[string]string) (driver.Result, error) {
	verb := ""
	for _, arg := range args {
		if arg == "init" || arg == "plan" {
			verb = arg
			break
		}
	}
	g.mu.Lock()
	if verb == "init" {
		g.initNow++
		if g.initNow > g.initMax {
			g.initMax = g.initNow
		}
		g.mu.Unlock()
		time.Sleep(30 * time.Millisecond)
		g.mu.Lock()
		g.initNow--
		g.mu.Unlock()
		return driver.Result{}, nil
	}
	g.verbNow++
	if g.verbNow > g.verbMax {
		g.verbMax = g.verbNow
	}
	g.verbSeen++
	if g.verbSeen >= 2 && !g.released {
		g.released = true
		close(g.releaseCh)
	}
	release := g.releaseCh
	g.mu.Unlock()
	select {
	case <-release:
	case <-time.After(2 * time.Second):
	}
	g.mu.Lock()
	g.verbNow--
	g.mu.Unlock()
	return driver.Result{Stdout: "ok"}, nil
}

func TestTerraformDriverSerializesInitNotVerbs(t *testing.T) {
	runner := &gateRunner{releaseCh: make(chan struct{})}
	d := driver.NewTerraform(runner)
	stack := manifest.Stack{Name: "svc", TerraformRoot: "secrets/terraform"}

	var wg sync.WaitGroup
	for range 3 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := d.Plan(context.Background(), stack, driver.Options{Backend: testBackend()}); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if runner.initMax != 1 {
		t.Errorf("max concurrent inits = %d, want 1", runner.initMax)
	}
	if runner.verbMax < 2 {
		t.Errorf("max concurrent verbs = %d, want at least 2 overlapping", runner.verbMax)
	}
}
