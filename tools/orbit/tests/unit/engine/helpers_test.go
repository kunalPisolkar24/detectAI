package engine_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/driver"
	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/engine"
	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/manifest"
	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/plan"
	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/secretsverify"
	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/state"
	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/values"
)

type driverCall struct {
	verb    string
	stack   string
	backend driver.Backend
	env     map[string]string
	targets []string
	planOut string
}

type fakeDriver struct {
	mu          sync.Mutex
	calls       []driverCall
	failOn      string
	stderr      string
	delay       time.Duration
	gates       map[string]chan struct{}
	inflight    int
	maxInflight int
	onCall      func(verb string)
}

func (f *fakeDriver) record(verb string, stack manifest.Stack, opts driver.Options) (driver.Result, error) {
	f.mu.Lock()
	f.calls = append(f.calls, driverCall{
		verb: verb, stack: stack.Name, backend: opts.Backend, env: opts.Env, targets: opts.Targets, planOut: opts.PlanOut,
	})
	if verb == "plan" && opts.PlanOut != "" {
		_ = os.WriteFile(opts.PlanOut, []byte("fake saved plan"), 0o600)
	}
	f.inflight++
	if f.inflight > f.maxInflight {
		f.maxInflight = f.inflight
	}
	delay := f.delay
	f.mu.Unlock()
	if f.onCall != nil {
		f.onCall(verb)
	}
	if gate, ok := f.gates[stack.Name]; ok {
		<-gate
	}
	if delay > 0 {
		time.Sleep(delay)
	}
	f.mu.Lock()
	f.inflight--
	f.mu.Unlock()
	if f.failOn == stack.Name {
		return driver.Result{ExitCode: 1, Stderr: f.stderr}, nil
	}
	return driver.Result{Stdout: "ok"}, nil
}

func (f *fakeDriver) Plan(_ context.Context, stack manifest.Stack, opts driver.Options) (driver.Result, error) {
	return f.record("plan", stack, opts)
}

func (f *fakeDriver) Apply(_ context.Context, stack manifest.Stack, opts driver.Options) (driver.Result, error) {
	return f.record("apply", stack, opts)
}

func (f *fakeDriver) Destroy(_ context.Context, stack manifest.Stack, opts driver.Options) (driver.Result, error) {
	return f.record("destroy", stack, opts)
}

func loadManifest(t *testing.T, content string) *manifest.Manifest {
	t.Helper()
	path := filepath.Join(t.TempDir(), "orbit.yaml")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	m, err := manifest.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

type recordingProgress struct {
	mu     sync.Mutex
	events []engine.Event
	onSend func(engine.Event)
}

func (r *recordingProgress) Send(event engine.Event) {
	r.mu.Lock()
	r.events = append(r.events, event)
	r.mu.Unlock()
	if r.onSend != nil {
		r.onSend(event)
	}
}

func (r *recordingProgress) snapshot() []engine.Event {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]engine.Event(nil), r.events...)
}

type composeCall struct {
	verb      string
	component string
	services  []string
	force     bool
}

type fakeCompose struct {
	mu          sync.Mutex
	calls       []composeCall
	err         error
	failFor     string
	stderr      string
	lines       []string
	snapshot    plan.Snapshot
	delay       time.Duration
	inflight    int
	maxInflight int
	seq         int
	starts      map[string]int
	ends        map[string]int
}

func (f *fakeCompose) enter(id string) {
	f.mu.Lock()
	f.seq++
	if f.starts == nil {
		f.starts = map[string]int{}
		f.ends = map[string]int{}
	}
	f.starts[id] = f.seq
	f.inflight++
	if f.inflight > f.maxInflight {
		f.maxInflight = f.inflight
	}
	delay := f.delay
	f.mu.Unlock()
	if delay > 0 {
		time.Sleep(delay)
	}
}

func (f *fakeCompose) exit(id string) {
	f.mu.Lock()
	f.seq++
	f.ends[id] = f.seq
	f.inflight--
	f.mu.Unlock()
}

func (f *fakeCompose) failureFor(id string) error {
	if f.err != nil {
		return f.err
	}
	if f.failFor == id {
		return errors.New("compose failed for " + id)
	}
	return nil
}

func (f *fakeCompose) Apply(_ context.Context, component manifest.Component, _ map[string]string, opts driver.ComponentOptions) (driver.Result, error) {
	f.enter(component.ID)
	defer f.exit(component.ID)
	if opts.OnOutput != nil {
		for _, line := range f.lines {
			opts.OnOutput(line)
		}
	}
	f.mu.Lock()
	f.calls = append(f.calls, composeCall{verb: "apply", component: component.ID, services: opts.Services, force: opts.ForceRecreate})
	err := f.failureFor(component.ID)
	stderr := f.stderr
	f.mu.Unlock()
	if err != nil {
		if stderr != "" {
			return driver.Result{ExitCode: 1, Stderr: stderr}, nil
		}
		return driver.Result{}, err
	}
	return driver.Result{Stdout: "ok"}, nil
}

func (f *fakeCompose) Destroy(_ context.Context, component manifest.Component, _ map[string]string) (driver.Result, error) {
	f.enter(component.ID)
	defer f.exit(component.ID)
	f.mu.Lock()
	f.calls = append(f.calls, composeCall{verb: "destroy", component: component.ID})
	err := f.failureFor(component.ID)
	f.mu.Unlock()
	if err != nil {
		return driver.Result{}, err
	}
	return driver.Result{Stdout: "ok"}, nil
}

func (f *fakeCompose) Inspect(_ context.Context, component manifest.Component, _ map[string]string) (plan.Snapshot, error) {
	f.enter(component.ID)
	defer f.exit(component.ID)
	if f.snapshot.Services == nil {
		return plan.Snapshot{Services: []plan.Service{{Name: "svc"}}}, nil
	}
	return f.snapshot, nil
}

type fakeCredentials struct {
	mu           sync.Mutex
	calls        []string
	err          error
	forErr       map[string]error
	dropNotes    []string
	dropErr      error
	dropCalls    []string
	seederCached bool
}

func (f *fakeCredentials) SeederStatus(_, _ string, stack manifest.Stack) (string, bool) {
	return stack.SeederRole, f.seederCached
}

func (f *fakeCredentials) For(_ context.Context, plane string, stack manifest.Stack) (map[string]string, error) {
	f.mu.Lock()
	f.calls = append(f.calls, plane+"/"+stack.Name)
	f.mu.Unlock()
	if err, ok := f.forErr[stack.Name]; ok && err != nil {
		return nil, err
	}
	if f.err != nil {
		return nil, f.err
	}
	return map[string]string{"CREDENTIAL": plane}, nil
}

func (f *fakeCredentials) DropSeeder(_ context.Context, plane, _ string, stack manifest.Stack) ([]string, error) {
	f.mu.Lock()
	f.dropCalls = append(f.dropCalls, plane+"/"+stack.Name)
	f.mu.Unlock()
	return f.dropNotes, f.dropErr
}

type fakeVerifier struct {
	mu         sync.Mutex
	notes      []string
	err        error
	calls      []string
	loadedKey  string
	loadedVal  string
	liveEmpty  bool
	liveErr    error
	liveCalls  []string
	reportRows []secretsverify.Row
	reportErr  error
}

func (f *fakeVerifier) Verify(_ context.Context, _ string, stack manifest.Stack, _ driver.Backend, _ map[string]string, loaded values.Values) ([]string, error) {
	f.calls = append(f.calls, stack.Name)
	if f.loadedKey != "" {
		f.loadedVal = loaded[f.loadedKey]
	}
	return f.notes, f.err
}

func (f *fakeVerifier) VerifyReport(_ context.Context, _ string, stack manifest.Stack, _ driver.Backend, _ map[string]string, loaded values.Values) ([]secretsverify.Row, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, stack.Name)
	if f.loadedKey != "" {
		f.loadedVal = loaded[f.loadedKey]
	}
	return f.reportRows, f.reportErr
}

func (f *fakeVerifier) LiveEmpty(_ context.Context, _ string, stack manifest.Stack, _ driver.Backend, _ map[string]string) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.liveCalls = append(f.liveCalls, stack.Name)
	return f.liveEmpty, f.liveErr
}

type fakeForcer struct {
	notes []string
	err   error
	calls []string
}

func (f *fakeForcer) ForceDelete(_ context.Context, _ string, _ driver.Backend, _ map[string]string, secretName string) ([]string, error) {
	f.calls = append(f.calls, secretName)
	return f.notes, f.err
}

type fakeAuditor struct {
	notes []string
	err   error
	calls []string
}

func (f *fakeAuditor) Check(_ context.Context, stack manifest.Stack, _ map[string]string) ([]string, error) {
	f.calls = append(f.calls, stack.Name)
	return f.notes, f.err
}

type ensureCall struct {
	plane   string
	backend driver.Backend
	env     map[string]string
}

type fakeEnsurer struct {
	mu    sync.Mutex
	calls []ensureCall
	err   error
}

func (f *fakeEnsurer) Ensure(_ context.Context, plane string, backend driver.Backend, env map[string]string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, ensureCall{plane: plane, backend: backend, env: env})
	return f.err
}

type storeCall struct {
	plane string
	slug  string
	verb  string
}

type fakeStore struct {
	mu              sync.Mutex
	calls           []storeCall
	restoreNotes    []string
	snapshotNotes   []string
	restoreErr      error
	snapshotErr     error
	status          state.Status
	statusErr       error
	backupNotes     []string
	backupErr       error
	restoreFrom     []string
	restoreFromErr  error
	forceSeen       *bool
	pathSeen        string
	purgeOutcome    state.PurgeOutcome
	purgeErr        error
	localRemoved    int
	localRemovedErr error
}

func (f *fakeStore) Restore(_ context.Context, plane, slug string, _ driver.Backend, _ map[string]string) ([]string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, storeCall{plane: plane, slug: slug, verb: "restore"})
	return f.restoreNotes, f.restoreErr
}

func (f *fakeStore) Snapshot(_ context.Context, plane, slug string, _ driver.Backend, _ map[string]string) ([]string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, storeCall{plane: plane, slug: slug, verb: "snapshot"})
	return f.snapshotNotes, f.snapshotErr
}

func (f *fakeStore) Status(_ context.Context, plane, slug string, _ driver.Backend, _ map[string]string) (state.Status, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, storeCall{plane: plane, slug: slug, verb: "status"})
	return f.status, f.statusErr
}

func (f *fakeStore) Backup(_ context.Context, plane, slug string, _ driver.Backend, _ map[string]string) ([]string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, storeCall{plane: plane, slug: slug, verb: "backup"})
	return f.backupNotes, f.backupErr
}

func (f *fakeStore) RestoreFrom(_ context.Context, plane, slug string, _ driver.Backend, _ map[string]string, path string, force bool) ([]string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, storeCall{plane: plane, slug: slug, verb: "restore-from"})
	f.pathSeen = path
	f.forceSeen = &force
	return f.restoreFrom, f.restoreFromErr
}

func (f *fakeStore) Purge(_ context.Context, plane, slug string, _ driver.Backend, _ map[string]string) (state.PurgeOutcome, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, storeCall{plane: plane, slug: slug, verb: "purge"})
	return f.purgeOutcome, f.purgeErr
}

func (f *fakeStore) RemoveLocalSnapshots(plane, slug string) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, storeCall{plane: plane, slug: slug, verb: "remove-local-snapshots"})
	return f.localRemoved, f.localRemovedErr
}

type fakeGenerator struct {
	content string
	count   int
	err     error
	calls   []string
}

func (f *fakeGenerator) Generate(_ context.Context, stack manifest.Stack, _ map[string]string) (string, int, error) {
	f.calls = append(f.calls, stack.Name)
	return f.content, f.count, f.err
}

type fakeApprover struct {
	mu    sync.Mutex
	err   error
	calls []string
}

func (f *fakeApprover) Approve(_ context.Context, plane string, stack manifest.Stack) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, plane+"/"+stack.Name)
	return f.err
}

func (f *fakeApprover) ApproveVerb(_ context.Context, verb, plane string, stack manifest.Stack) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, verb+" "+plane+"/"+stack.Name)
	return f.err
}

type fakeGuard struct {
	mu    sync.Mutex
	notes []string
	err   error
	calls []string
}

func (f *fakeGuard) Check(_ context.Context, stack manifest.Stack, _ map[string]string, planOutput string) ([]string, error) {
	f.mu.Lock()
	f.calls = append(f.calls, stack.Name+"|"+planOutput)
	f.mu.Unlock()
	return f.notes, f.err
}

func calledStacks(f *fakeDriver) []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	names := make([]string, 0, len(f.calls))
	for _, call := range f.calls {
		names = append(names, call.stack)
	}
	return names
}
