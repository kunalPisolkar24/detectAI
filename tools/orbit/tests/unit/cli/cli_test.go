package cli_test

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/cli"
	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/engine"
	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/manifest"
)

const catalog = `version: 1
project: detectai
planes:
  floci: {endpoint: http://localhost:4566}
  aws: {}
  dev: {}
defaults:
  region: ap-southeast-2
layers:
  - name: infra
    stacks:
      - {name: infra, slug: infra, driver: terraform, seeder_role: detectai-infra-seeder}
    components:
      - {id: db, label: DB, stack: infra}
      - {id: queue, label: Queue, stack: infra}
  - name: observability
    planes: [floci, aws]
    stacks:
      - {name: observability, slug: observability, driver: terraform, seeder_role: detectai-observability-seeder}
    components:
      - {id: observability, label: Observability, stack: observability}
`

type runCall struct {
	components []string
	plane      string
	verb       string
	account    string
	opts       engine.RunOptions
}

type fakeRunner struct {
	calls   []runCall
	results []engine.Result
	err     error
}

func (f *fakeRunner) Run(_ context.Context, components []manifest.Component, plane, verb, account string, opts ...engine.RunOptions) ([]engine.Result, error) {
	var ids []string
	for _, component := range components {
		ids = append(ids, component.ID)
	}
	call := runCall{components: ids, plane: plane, verb: verb, account: account}
	if len(opts) > 0 {
		call.opts = opts[0]
	}
	f.calls = append(f.calls, call)
	return f.results, f.err
}

type fakeCarrier struct {
	account      string
	serial       string
	needsToken   bool
	checkErr     error
	prepareErr   error
	prepares     []string
	sessionOnly  []string
	refreshes    []string
	clearNotes   []string
	refreshNotes []string
}

func (f *fakeCarrier) Check(_ context.Context, _ []manifest.Stack, plane string) (string, string, bool, error) {
	if f.checkErr != nil {
		return "", "", false, f.checkErr
	}
	account := f.account
	if account == "" {
		account = "000000000000"
	}
	return account, f.serial, f.needsToken, nil
}

func (f *fakeCarrier) Prepare(_ context.Context, _ []manifest.Stack, _, _, _, token string) error {
	f.prepares = append(f.prepares, token)
	return f.prepareErr
}

func (f *fakeCarrier) PrepareSessionOnly(_ context.Context, _ []manifest.Stack, _, _, _, token string) error {
	f.sessionOnly = append(f.sessionOnly, token)
	return f.prepareErr
}

func (f *fakeCarrier) Clear(_ context.Context, _ []manifest.Stack, _, _ string) ([]string, error) {
	return f.clearNotes, nil
}

func (f *fakeCarrier) Refresh(_ context.Context, _ []manifest.Stack, _, _, _, token string) ([]string, error) {
	f.refreshes = append(f.refreshes, token)
	return f.refreshNotes, nil
}

type fakePreflight struct {
	notes []string
	err   error
}

func (f *fakePreflight) Check(_ context.Context, _ []manifest.Stack, _, _ string) ([]string, error) {
	return f.notes, f.err
}

type fakeState struct {
	view        []engine.StackState
	verifyNotes []string
	verifyErr   error
	backupNotes []string
	verifies    []string
	backups     []string
	restores    []string
	drops       []string
}

func (f *fakeState) StateStatus(_ context.Context, _, _ string, _ []manifest.Stack) ([]engine.StackState, error) {
	return f.view, nil
}

func (f *fakeState) BackupState(_ context.Context, _, _, stack string) ([]string, error) {
	f.backups = append(f.backups, stack)
	return f.backupNotes, nil
}

func (f *fakeState) RestoreState(_ context.Context, _, _, stack, path string, force bool) ([]string, error) {
	f.restores = append(f.restores, stack+"|"+path)
	return []string{"note: restored"}, nil
}

func (f *fakeState) RecoverState(_ context.Context, _, _, stack string) ([]string, error) {
	return []string{"note: recovered " + stack}, nil
}

func (f *fakeState) VerifyState(_ context.Context, _, _, stack string) ([]string, error) {
	f.verifies = append(f.verifies, stack)
	return f.verifyNotes, f.verifyErr
}

func (f *fakeState) DropSeederState(_ context.Context, _, _, stack string) ([]string, error) {
	f.drops = append(f.drops, stack)
	return []string{"dropped seeder role for " + stack}, nil
}

type fakeApproval struct{ needs bool }

func (f fakeApproval) NeedsConfirmation(_ string, _ manifest.Stack) bool { return f.needs }

func (f fakeApproval) ConfirmFor(_ string, _ string, _ []manifest.Stack) {}

type harness struct {
	deps    cli.Deps
	runner  *fakeRunner
	carrier *fakeCarrier
	state   *fakeState
	stdout  *bytes.Buffer
	stderr  *bytes.Buffer
	env     map[string]string
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	path := filepath.Join(t.TempDir(), "orbit.yaml")
	if err := os.WriteFile(path, []byte(catalog), 0o600); err != nil {
		t.Fatal(err)
	}
	m, err := manifest.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	h := &harness{
		runner:  &fakeRunner{results: []engine.Result{{Component: "db", Status: "planned", Notes: []string{"note: ok"}}}},
		carrier: &fakeCarrier{serial: "arn:aws:iam::123456789012:mfa/alice"},
		state:   &fakeState{},
		stdout:  &bytes.Buffer{},
		stderr:  &bytes.Buffer{},
		env:     map[string]string{},
	}
	h.deps = cli.Deps{
		Manifest:  m,
		Runner:    h.runner,
		Carrier:   h.carrier,
		Preflight: &fakePreflight{notes: []string{"newrelic: account 123456 (detectai-eu)"}},
		State:     h.state,
		Approval:  fakeApproval{needs: true},
		Stdout:    h.stdout,
		Stderr:    h.stderr,
		Stdin:     strings.NewReader(""),
		Env:       func(key string) string { return h.env[key] },
	}
	return h
}

func (h *harness) run(args ...string) int {
	return cli.Run(context.Background(), args, h.deps)
}

func TestPlanDispatch(t *testing.T) {
	h := newHarness(t)
	if code := h.run("plan", "--plane", "floci", "db"); code != 0 {
		t.Fatalf("code = %d, stderr = %s", code, h.stderr.String())
	}
	if len(h.runner.calls) != 1 {
		t.Fatalf("runner calls = %+v", h.runner.calls)
	}
	call := h.runner.calls[0]
	if call.verb != "plan" || call.plane != "floci" || len(call.components) != 1 || call.components[0] != "db" {
		t.Errorf("call = %+v", call)
	}
	if !strings.Contains(h.stdout.String(), "note: ok") || !strings.Contains(h.stdout.String(), "db planned") {
		t.Errorf("stdout = %q", h.stdout.String())
	}
	if len(h.carrier.sessionOnly) != 1 || len(h.carrier.prepares) != 0 {
		t.Errorf("floci plan should prepare session-only: sessionOnly=%v prepares=%v", h.carrier.sessionOnly, h.carrier.prepares)
	}
}

func TestFlociApplyUsesFullPrepare(t *testing.T) {
	h := newHarness(t)
	if code := h.run("apply", "--plane", "floci", "--yes", "db"); code != 0 {
		t.Fatalf("code = %d, stderr = %s", code, h.stderr.String())
	}
	if len(h.carrier.prepares) != 1 || len(h.carrier.sessionOnly) != 0 {
		t.Errorf("floci apply should fully prepare: prepares=%v sessionOnly=%v", h.carrier.prepares, h.carrier.sessionOnly)
	}
}

func TestApplyRequiresYesWhenApprovalNeeded(t *testing.T) {
	h := newHarness(t)
	if code := h.run("apply", "--plane", "aws", "db"); code != 2 {
		t.Fatalf("code = %d, want 2 (stderr = %s)", code, h.stderr.String())
	}
	if len(h.runner.calls) != 0 {
		t.Errorf("runner should not run without --yes: %+v", h.runner.calls)
	}
	if !strings.Contains(h.stderr.String(), "--yes") {
		t.Errorf("stderr = %q", h.stderr.String())
	}

	h2 := newHarness(t)
	if code := h2.run("apply", "--plane", "aws", "--yes", "db"); code != 0 {
		t.Fatalf("code = %d with --yes (stderr = %s)", code, h2.stderr.String())
	}
	if len(h2.runner.calls) != 1 {
		t.Errorf("runner calls = %+v", h2.runner.calls)
	}
}

func TestDestroyOptionsMapped(t *testing.T) {
	h := newHarness(t)
	if code := h.run("destroy", "--plane", "aws", "--yes", "--purge-state", "--drop-seeder", "--force-delete", "db"); code != 0 {
		t.Fatalf("code = %d, stderr = %s", code, h.stderr.String())
	}
	if len(h.runner.calls) != 1 {
		t.Fatalf("calls = %+v", h.runner.calls)
	}
	opts := h.runner.calls[0].opts.Destroy
	if !opts.PurgeState || !opts.DropSeeder || !opts.ForceDelete {
		t.Errorf("destroy opts = %+v", opts)
	}
}

func TestDestroyFlagsRejectedForPlan(t *testing.T) {
	h := newHarness(t)
	if code := h.run("plan", "--purge-state", "db"); code != 2 {
		t.Fatalf("code = %d, want 2", code)
	}
	if len(h.runner.calls) != 0 {
		t.Errorf("runner should not run: %+v", h.runner.calls)
	}
}

func TestUnknownTargetAndVerb(t *testing.T) {
	h := newHarness(t)
	if code := h.run("plan", "nope"); code != 2 {
		t.Errorf("unknown target code = %d, want 2", code)
	}
	if code := h.run("bogusverb"); code != 2 {
		t.Errorf("unknown verb code = %d, want 2", code)
	}
	if len(h.runner.calls) != 0 {
		t.Errorf("runner should not run: %+v", h.runner.calls)
	}
}

func TestMFATokenFromEnvAndStdin(t *testing.T) {
	h := newHarness(t)
	h.carrier.needsToken = true
	h.env["ORBIT_MFA_TOKEN"] = "123456"
	if code := h.run("plan", "db"); code != 0 {
		t.Fatalf("code = %d, stderr = %s", code, h.stderr.String())
	}
	if len(h.carrier.sessionOnly) != 1 || h.carrier.sessionOnly[0] != "123456" {
		t.Errorf("session-only prepares = %v, want the env token", h.carrier.sessionOnly)
	}

	h2 := newHarness(t)
	h2.carrier.needsToken = true
	h2.deps.Stdin = strings.NewReader("654321\n")
	if code := h2.run("plan", "db"); code != 0 {
		t.Fatalf("code = %d, stderr = %s", code, h2.stderr.String())
	}
	if len(h2.carrier.sessionOnly) != 1 || h2.carrier.sessionOnly[0] != "654321" {
		t.Errorf("session-only prepares = %v, want the stdin token", h2.carrier.sessionOnly)
	}

	h3 := newHarness(t)
	h3.carrier.needsToken = true
	if code := h3.run("plan", "db"); code != 2 {
		t.Errorf("missing token code = %d, want 2", code)
	}
	if len(h3.runner.calls) != 0 {
		t.Errorf("runner should not run without a token: %+v", h3.runner.calls)
	}
}

func TestCheckPrintsCarrierAndPreflight(t *testing.T) {
	h := newHarness(t)
	h.carrier.needsToken = true
	if code := h.run("check", "--plane", "aws"); code != 0 {
		t.Fatalf("code = %d, stderr = %s", code, h.stderr.String())
	}
	out := h.stdout.String()
	if !strings.Contains(out, "carrier: account 000000000000") || !strings.Contains(out, "MFA required") {
		t.Errorf("stdout = %q", out)
	}
	if !strings.Contains(out, "newrelic: account 123456 (detectai-eu)") {
		t.Errorf("stdout missing preflight note: %q", out)
	}
}

func TestVerifyDispatch(t *testing.T) {
	h := newHarness(t)
	h.state.verifyNotes = []string{"verify: seeded plane matches values (4 keys matched)"}
	if code := h.run("verify", "db"); code != 0 {
		t.Fatalf("code = %d, stderr = %s", code, h.stderr.String())
	}
	if len(h.state.verifies) != 1 || h.state.verifies[0] != "infra" {
		t.Errorf("verifies = %v, want the infra stack resolved from db", h.state.verifies)
	}
	if !strings.Contains(h.stdout.String(), "verify: seeded plane matches") {
		t.Errorf("stdout = %q", h.stdout.String())
	}

	h2 := newHarness(t)
	h2.state.verifyErr = errors.New("verify failed: PORT is missing")
	if code := h2.run("verify", "db"); code != 1 {
		t.Errorf("code = %d, want 1 on verify failure", code)
	}
}

func TestStateStatusAndBackup(t *testing.T) {
	h := newHarness(t)
	h.state.view = []engine.StackState{{
		Stack: "infra", Slug: "infra", Bucket: "b", Key: "infra/floci/terraform.tfstate", LedgerPresent: true,
		Snapshots: []engine.SnapshotInfo{{Path: "/tmp/latest.tfstate", Serial: 7, SavedAt: "2026-12-06T12:00:00Z", Latest: true}},
	}}
	if code := h.run("state", "status", "db"); code != 0 {
		t.Fatalf("code = %d, stderr = %s", code, h.stderr.String())
	}
	out := h.stdout.String()
	if !strings.Contains(out, "infra ledger present b/infra/floci/terraform.tfstate") || !strings.Contains(out, "serial 7") {
		t.Errorf("stdout = %q", out)
	}

	h.state.backupNotes = []string{"note: saved local state snapshot"}
	if code := h.run("state", "backup", "db"); code != 0 {
		t.Fatalf("backup code = %d, stderr = %s", code, h.stderr.String())
	}
	if len(h.state.backups) != 1 || h.state.backups[0] != "infra" {
		t.Errorf("backups = %v", h.state.backups)
	}
}

func TestStateStatusPerStackError(t *testing.T) {
	h := newHarness(t)
	h.state.view = []engine.StackState{
		{Stack: "infra", Slug: "infra", Bucket: "b", Key: "infra/floci/terraform.tfstate", LedgerPresent: true},
		{Stack: "bad", Slug: "bad", Bucket: "detectai-bad-tfstate-000000000000", Key: "bad/floci/terraform.tfstate", Err: "no session for bad\nsecond line"},
	}
	if code := h.run("state", "status", "db"); code != 1 {
		t.Fatalf("code = %d, want 1 when a stack view carries an error (stderr = %s)", code, h.stderr.String())
	}
	out := h.stdout.String()
	if !strings.Contains(out, "infra ledger present") {
		t.Errorf("stdout missing ledger line: %q", out)
	}
	errOut := h.stderr.String()
	for _, want := range []string{"bad error: no session for bad", "second line"} {
		if !strings.Contains(errOut, want) {
			t.Errorf("stderr missing %q: %q", want, errOut)
		}
	}
}

func TestSessionRefreshUsesToken(t *testing.T) {
	h := newHarness(t)
	h.carrier.needsToken = true
	h.carrier.refreshNotes = []string{"refreshed session for detectai-infra-seeder"}
	h.env["ORBIT_MFA_TOKEN"] = "123456"
	if code := h.run("session", "refresh", "db"); code != 0 {
		t.Fatalf("code = %d, stderr = %s", code, h.stderr.String())
	}
	if len(h.carrier.refreshes) != 1 || h.carrier.refreshes[0] != "123456" {
		t.Errorf("refreshes = %v", h.carrier.refreshes)
	}
	if !strings.Contains(h.stdout.String(), "refreshed session") {
		t.Errorf("stdout = %q", h.stdout.String())
	}
}

func TestFlagsAfterPositionalArgs(t *testing.T) {
	h := newHarness(t)
	if code := h.run("state", "status", "db", "--plane", "floci"); code != 0 {
		t.Fatalf("code = %d, stderr = %s", code, h.stderr.String())
	}
	if code := h.run("plan", "db", "--plane=floci"); code != 0 {
		t.Fatalf("code = %d, stderr = %s", code, h.stderr.String())
	}
	if len(h.runner.calls) != 1 || h.runner.calls[0].plane != "floci" {
		t.Errorf("calls = %+v", h.runner.calls)
	}
	if code := h.run("plan", "db", "--bogus"); code != 2 {
		t.Errorf("unknown flag code = %d, want 2", code)
	}
}

func TestStackNameResolvesToComponents(t *testing.T) {
	h := newHarness(t)
	h.deps.Approval = fakeApproval{needs: false}
	if code := h.run("plan", "infra"); code != 0 {
		t.Fatalf("code = %d, stderr = %s", code, h.stderr.String())
	}
	if len(h.runner.calls) != 1 || len(h.runner.calls[0].components) != 2 {
		t.Errorf("calls = %+v, want both infra components", h.runner.calls)
	}
}
