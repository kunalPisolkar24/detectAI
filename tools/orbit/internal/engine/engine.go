package engine

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"
	"sync"

	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/carrier"
	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/component"
	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/driver"
	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/inject"
	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/manifest"
	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/plan"
	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/secretsverify"
	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/state"
	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/values"
)

type StateEnsurer interface {
	Ensure(ctx context.Context, plane string, backend driver.Backend, env map[string]string) error
}

type StateStore interface {
	Restore(ctx context.Context, plane, slug string, backend driver.Backend, env map[string]string) ([]string, error)
	Snapshot(ctx context.Context, plane, slug string, backend driver.Backend, env map[string]string) ([]string, error)
	Status(ctx context.Context, plane, slug string, backend driver.Backend, env map[string]string) (state.Status, error)
	Backup(ctx context.Context, plane, slug string, backend driver.Backend, env map[string]string) ([]string, error)
	RestoreFrom(ctx context.Context, plane, slug string, backend driver.Backend, env map[string]string, path string, force bool) ([]string, error)
	Purge(ctx context.Context, plane, slug string, backend driver.Backend, env map[string]string) (state.PurgeOutcome, error)
}

type Approver interface {
	Approve(ctx context.Context, plane string, stack manifest.Stack) error
	ApproveVerb(ctx context.Context, verb, plane string, stack manifest.Stack) error
}

type PlanGuard interface {
	Check(ctx context.Context, stack manifest.Stack, env map[string]string, planOutput string) ([]string, error)
}

type ImportGenerator interface {
	Generate(ctx context.Context, stack manifest.Stack, env map[string]string) (string, int, error)
}

type Auditor interface {
	Check(ctx context.Context, stack manifest.Stack, env map[string]string) ([]string, error)
}

type SecretsVerifier interface {
	Verify(ctx context.Context, plane string, stack manifest.Stack, backend driver.Backend, env map[string]string, loaded values.Values) ([]string, error)
	VerifyReport(ctx context.Context, plane string, stack manifest.Stack, backend driver.Backend, env map[string]string, loaded values.Values) ([]secretsverify.Row, error)
	LiveEmpty(ctx context.Context, plane string, stack manifest.Stack, backend driver.Backend, env map[string]string) (bool, error)
}

type SeederDropper interface {
	DropSeeder(ctx context.Context, plane, account string, stack manifest.Stack) ([]string, error)
}

// OutputInvalidator drops cached terraform outputs for a stack after a
// successful apply rewrote its state. Optional.
type OutputInvalidator interface {
	Invalidate(stack string)
}

type SecretForcer interface {
	ForceDelete(ctx context.Context, plane string, backend driver.Backend, env map[string]string, secretName string) ([]string, error)
}

type DestroyOptions struct {
	PurgeState  bool
	DropSeeder  bool
	ForceDelete bool
}

type RunOptions struct {
	Destroy DestroyOptions
}

type Runner struct {
	Manifest    *manifest.Manifest
	Resolver    *values.Resolver
	Driver      driver.Driver
	Compose     driver.ComponentDriver
	Credentials carrier.Credentials
	Ensurer     StateEnsurer
	Store       StateStore
	Prober      func(ctx context.Context, endpoint string) error
	Approver    Approver
	Guard       PlanGuard
	Recoverer   ImportGenerator
	Auditor     Auditor
	Verifier    SecretsVerifier
	Forcer      SecretForcer
	// Outputs, when set, is invalidated per stack after a successful apply.
	Outputs  OutputInvalidator
	Graph    *component.Graph
	Progress Progress
}

type Result struct {
	Component             string
	Stack                 string
	Status                string
	Detail                string
	Notes                 []string
	Verification          []secretsverify.Row
	Driver                driver.Result
	Err                   error
	PurgedVersions        int
	LocalSnapshotsRemoved int
	StateAlreadyGone      bool
}

type Event struct {
	Type       string
	Components []string
	Component  string
	Line       string
	Result     Result
	Results    []Result
	Err        error
	// Gen identifies the run generation a consumer (the TUI) started;
	// events from superseded generations are ignored by that consumer.
	Gen int
}

type Progress interface {
	Send(Event)
}

type ChannelProgress struct {
	Ch chan<- Event
}

func (c ChannelProgress) Send(event Event) {
	if c.Ch == nil {
		return
	}
	// Output lines are high-volume and safe to drop; lifecycle events
	// (start/done/complete) must never wedge a run on a full channel.
	if event.Type == "output" {
		select {
		case c.Ch <- event:
		default:
		}
		return
	}
	c.Ch <- event
}

type work struct {
	component  manifest.Component
	components []manifest.Component
	aliases    []string
	targets    []string
}

func (r *Runner) Run(
	ctx context.Context,
	components []manifest.Component,
	plane, verb, account string,
	opts ...RunOptions,
) ([]Result, error) {
	if verb != "plan" && verb != "apply" && verb != "destroy" {
		return nil, fmt.Errorf("unknown verb %q", verb)
	}
	var runOpts RunOptions
	if len(opts) > 0 {
		runOpts = opts[0]
	}
	if err := r.validateWiring(components, plane); err != nil {
		return nil, err
	}
	graph := r.Graph
	if graph == nil {
		graph = component.New(r.Manifest)
	}
	ids := make([]string, 0, len(components))
	for _, item := range components {
		ids = append(ids, item.ID)
	}
	ordered, err := graph.Order(ids)
	if err != nil {
		return nil, err
	}
	if verb == "destroy" {
		ordered = component.Reverse(ordered)
	}

	works := groupWork(r.Manifest, ordered, plane)
	if verb == "destroy" && (runOpts.Destroy.PurgeState || runOpts.Destroy.DropSeeder) {
		for _, item := range works {
			if len(item.targets) > 0 {
				return nil, fmt.Errorf("--purge-state and --drop-seeder require destroying the whole %q stack, not selected components (%s)", item.component.Stack, strings.Join(item.targets, ", "))
			}
		}
	}
	return r.runLevels(ctx, graph, works, plane, verb, account, runOpts)
}

func (r *Runner) validateWiring(components []manifest.Component, plane string) error {
	var missing []string
	if r.Manifest == nil {
		missing = append(missing, "Manifest")
	}
	if r.Resolver == nil {
		missing = append(missing, "Resolver")
	}
	if r.Credentials == nil {
		missing = append(missing, "Credentials")
	}
	if r.Ensurer == nil {
		missing = append(missing, "Ensurer")
	}
	if r.Store == nil {
		missing = append(missing, "Store")
	}
	if r.Approver == nil {
		missing = append(missing, "Approver")
	}
	if r.Guard == nil {
		missing = append(missing, "Guard")
	}
	needDriver, needCompose := false, false
	for _, item := range components {
		if len(item.Planes) > 0 && !slices.Contains(item.Planes, plane) {
			continue
		}
		if plane == "dev" && item.Compose != "" {
			needCompose = true
		} else {
			needDriver = true
		}
	}
	if needDriver && r.Driver == nil {
		missing = append(missing, "Driver")
	}
	if needCompose && r.Compose == nil {
		missing = append(missing, "Compose")
	}
	if len(missing) > 0 {
		return fmt.Errorf("runner is not fully wired: missing %s", strings.Join(missing, ", "))
	}
	return nil
}

func (r *Runner) runLevels(
	ctx context.Context,
	graph *component.Graph,
	works []work,
	plane, verb, account string,
	runOpts RunOptions,
) ([]Result, error) {
	levels := workLevels(graph, works, plane != "dev")
	if verb == "destroy" {
		slices.Reverse(levels)
	}
	results := make([]Result, 0, len(works))
	for _, level := range levels {
		for _, index := range level {
			ids := append([]string{works[index].component.ID}, works[index].aliases...)
			r.emit(Event{Type: "start", Components: ids})
		}
		levelResults := make([]Result, len(level))
		var wg sync.WaitGroup
		for slot, index := range level {
			wg.Add(1)
			go func() {
				defer wg.Done()
				levelResults[slot] = r.runWork(ctx, works[index].component, plane, verb, account, works[index].targets, runOpts)
			}()
		}
		wg.Wait()
		failed := false
		for slot, index := range level {
			result := levelResults[slot]
			results = append(results, result)
			r.emit(Event{Type: "done", Result: result})
			for _, alias := range works[index].aliases {
				copy := result
				copy.Component = alias
				results = append(results, copy)
				r.emit(Event{Type: "done", Result: copy})
			}
			if result.Status == "failed" {
				failed = true
			}
			// A component skipped because its values are missing/invalid
			// must block dependents; intentional plane skips do not.
			if result.Status == "skipped" && result.Err != nil {
				item := works[index].component
				if len(item.Planes) == 0 || slices.Contains(item.Planes, plane) {
					failed = true
				}
			}
		}
		if failed {
			return results, nil
		}
	}
	return results, nil
}

func workLevels(graph *component.Graph, works []work, useLayers bool) [][]int {
	byID := make(map[string]int)
	for i := range works {
		for _, item := range works[i].components {
			byID[item.ID] = i
		}
	}
	deps := make([][]int, len(works))
	for i := range works {
		seen := map[int]bool{}
		for _, item := range works[i].components {
			for _, depID := range graph.Dependencies(item) {
				if j, ok := byID[depID]; ok && j != i && !seen[j] {
					seen[j] = true
					deps[i] = append(deps[i], j)
				}
			}
		}
		if useLayers {
			rank := component.LayerRank(works[i].component.Layer)
			for j := range works {
				if j != i && component.LayerRank(works[j].component.Layer) < rank && !seen[j] {
					seen[j] = true
					deps[i] = append(deps[i], j)
				}
			}
		}
	}
	depths := make([]int, len(works))
	state := make([]int, len(works))
	var depth func(int) int
	depth = func(i int) int {
		if state[i] == 2 {
			return depths[i]
		}
		if state[i] == 1 {
			return 0
		}
		state[i] = 1
		max := -1
		for _, j := range deps[i] {
			if d := depth(j); d > max {
				max = d
			}
		}
		state[i] = 2
		depths[i] = max + 1
		return depths[i]
	}
	buckets := map[int][]int{}
	maxDepth := -1
	for i := range works {
		d := depth(i)
		buckets[d] = append(buckets[d], i)
		if d > maxDepth {
			maxDepth = d
		}
	}
	levels := make([][]int, 0, maxDepth+1)
	for d := 0; d <= maxDepth; d++ {
		if level := buckets[d]; len(level) > 0 {
			levels = append(levels, level)
		}
	}
	return levels
}

func (r *Runner) emit(event Event) {
	if r.Progress != nil {
		r.Progress.Send(event)
	}
}

func groupWork(m *manifest.Manifest, ordered []manifest.Component, plane string) []work {
	groups := make([]work, 0, len(ordered))
	byKey := map[string]int{}
	for _, item := range ordered {
		if len(item.Planes) > 0 && !slices.Contains(item.Planes, plane) {
			groups = append(groups, work{component: item, components: []manifest.Component{item}})
			continue
		}
		key := item.Stack
		if plane == "dev" && item.Compose != "" {
			key = item.ID
		}
		if index, ok := byKey[key]; ok {
			groups[index].components = append(groups[index].components, item)
			groups[index].aliases = append(groups[index].aliases, item.ID)
			continue
		}
		byKey[key] = len(groups)
		groups = append(groups, work{component: item, components: []manifest.Component{item}})
	}
	for i := range groups {
		groups[i].targets = targetsFor(m, groups[i].components)
	}
	return groups
}

func targetsFor(m *manifest.Manifest, selected []manifest.Component) []string {
	modules := map[string]bool{}
	for _, component := range selected {
		for module := range modulesFor(m, component) {
			modules[module] = true
		}
	}
	if len(modules) == 0 {
		return nil
	}
	full := map[string]bool{}
	for _, component := range m.Components {
		if component.Stack != selected[0].Stack {
			continue
		}
		for module := range modulesFor(m, component) {
			full[module] = true
		}
	}
	if maps.Equal(modules, full) {
		return nil
	}
	return slices.Sorted(maps.Keys(modules))
}

func modulesFor(m *manifest.Manifest, component manifest.Component) map[string]bool {
	modules := map[string]bool{}
	for _, resource := range component.Resources {
		schema, ok := m.Schema.Resources[resource.Type]
		if !ok || schema.TFModule == "" {
			continue
		}
		modules["module."+schema.TFModule+"[0]"] = true
	}
	return modules
}

func (r *Runner) runWork(
	ctx context.Context,
	item manifest.Component,
	plane, verb, account string,
	targets []string,
	runOpts RunOptions,
) Result {
	result := Result{Component: item.ID}
	if len(item.Planes) > 0 && !slices.Contains(item.Planes, plane) {
		result.Status = "skipped"
		result.Err = fmt.Errorf("component %q is not supported on plane %q yet", item.ID, plane)
		return result
	}

	stack, ok := r.stackNamed(item.Stack)
	if !ok {
		result.Status = "failed"
		result.Err = fmt.Errorf("component %q references unknown stack %q", item.ID, item.Stack)
		return result
	}
	result.Stack = stack.Name

	if verb != "plan" {
		if r.Approver == nil {
			result.Status = "failed"
			result.Err = fmt.Errorf("confirmation approval is not wired for %s on stack %q", verb, stack.Name)
			return result
		}
		if err := r.Approver.ApproveVerb(ctx, verb, plane, stack); err != nil {
			result.Status = "failed"
			result.Err = err
			return result
		}
	}
	if verb == "destroy" {
		probeBackend := driver.BackendFor(r.Manifest, stack, plane, account)
		if runOpts.Destroy.ForceDelete && probeBackend.Endpoint == "" && r.Forcer == nil {
			result.Status = "failed"
			result.Err = fmt.Errorf("force-delete is not wired for stack %q", stack.Name)
			return result
		}
		if runOpts.Destroy.DropSeeder {
			if _, ok := r.Credentials.(SeederDropper); !ok {
				result.Status = "failed"
				result.Err = fmt.Errorf("dropping seeder role for stack %q is not supported by the configured credentials", stack.Name)
				return result
			}
		}
	}

	backend, env, loaded, err, skip := r.prepareStack(ctx, stack, plane, account)
	if err != nil {
		result.Status = "failed"
		if skip {
			result.Status = "skipped"
		}
		result.Err = err
		return result
	}

	if plane == "dev" && item.Compose != "" {
		return r.runComposeWork(ctx, item, verb, env, result)
	}
	if err := r.Ensurer.Ensure(ctx, plane, backend, env); err != nil {
		result.Status = "failed"
		result.Err = err
		return result
	}
	skipRestore := false
	if backend.Endpoint != "" && r.Verifier != nil && hasSecretsResources(r.Manifest, stack) {
		if status, err := r.Store.Status(ctx, plane, stack.Slug, backend, env); err == nil && !status.LedgerPresent {
			if empty, perr := r.Verifier.LiveEmpty(ctx, plane, stack, backend, env); perr == nil && empty {
				skipRestore = true
				result.Notes = append(result.Notes, "note: starting fresh after emulator restart")
			}
		}
	}
	var notes []string
	if !skipRestore {
		var err error
		notes, err = r.Store.Restore(ctx, plane, stack.Slug, backend, env)
		result.Notes = append(result.Notes, notes...)
		if err != nil {
			result.Status = "failed"
			result.Err = err
			return result
		}
	}
	opts := driver.Options{Backend: backend, Env: env, Targets: targets}
	var executed driver.Result
	switch verb {
	case "plan":
		executed, err = r.Driver.Plan(ctx, stack, opts)
	case "apply":
		planFile, ferr := os.CreateTemp("", "orbit-plan-*.tfplan")
		if ferr != nil {
			result.Status = "failed"
			result.Err = fmt.Errorf("create saved plan file: %w", ferr)
			return result
		}
		planPath := planFile.Name()
		planFile.Close()
		defer os.Remove(planPath)
		opts.PlanOut = planPath
		planned, planErr := r.Driver.Plan(ctx, stack, opts)
		if planErr != nil {
			result.Status = "failed"
			result.Err = planErr
			return result
		}
		if planned.ExitCode != 0 {
			result.Status = "failed"
			result.Err = exitError("plan", planned)
			return result
		}
		notes, err = r.Guard.Check(ctx, stack, env, planned.Stdout)
		result.Notes = append(result.Notes, notes...)
		if err != nil {
			result.Status = "failed"
			result.Err = err
			return result
		}
		executed, err = r.Driver.Apply(ctx, stack, opts)
	default:
		executed, err = r.Driver.Destroy(ctx, stack, opts)
	}
	result = finish(result, executed, err, verb)
	if result.Status == "applied" {
		notes, err = r.Store.Snapshot(ctx, plane, stack.Slug, backend, env)
		result.Notes = append(result.Notes, notes...)
		if err != nil {
			result.Status = "failed"
			result.Err = err
		} else if r.Outputs != nil {
			r.Outputs.Invalidate(stack.Name)
		}
	}
	if result.Status == "applied" && r.Auditor != nil && stack.Slug == "observability" {
		notes, err = r.Auditor.Check(ctx, stack, env)
		result.Notes = append(result.Notes, notes...)
		if err != nil {
			result.Status = "failed"
			result.Err = err
		}
	}
	if result.Status == "applied" && r.Verifier != nil && hasSecretsResources(r.Manifest, stack) {
		rows, verr := r.Verifier.VerifyReport(ctx, plane, stack, backend, env, loaded)
		result.Verification = rows
		if verr != nil {
			result.Status = "failed"
			result.Err = verr
		} else {
			matched := 0
			for _, row := range rows {
				if row.Status == "matched" {
					matched++
				}
			}
			result.Detail = fmt.Sprintf("verified — %d keys matched", matched)
		}
	}
	if verb == "destroy" && result.Status == "destroyed" {
		// Snapshot the post-destroy (empty) ledger so a later auto-restore
		// cannot resurrect destroyed resources from a pre-destroy snapshot.
		notes, err = r.Store.Snapshot(ctx, plane, stack.Slug, backend, env)
		result.Notes = append(result.Notes, notes...)
		if err != nil {
			result.Status = "failed"
			result.Err = err
			return result
		}
		if runOpts.Destroy.ForceDelete {
			if backend.Endpoint != "" {
				result.Notes = append(result.Notes, "note: --force-delete has no effect on the emulator (0-day recovery window)")
			} else if r.Forcer == nil {
				result.Status = "failed"
				result.Err = fmt.Errorf("force-delete is not wired for stack %q", stack.Name)
				return result
			} else {
				for _, name := range secretBlobNames(r.Manifest, stack) {
					ran, err := r.Forcer.ForceDelete(ctx, plane, backend, env, name)
					result.Notes = append(result.Notes, ran...)
					if err != nil {
						result.Status = "failed"
						result.Err = err
						return result
					}
				}
			}
		}
		if runOpts.Destroy.PurgeState {
			outcome, err := r.Store.Purge(ctx, plane, stack.Slug, backend, env)
			result.Notes = append(result.Notes, outcome.Notes...)
			result.PurgedVersions = outcome.Versions
			result.LocalSnapshotsRemoved = outcome.LocalSnapshots
			result.StateAlreadyGone = outcome.AlreadyGone
			if err != nil {
				result.Status = "failed"
				result.Err = err
				return result
			}
		}
		if runOpts.Destroy.DropSeeder {
			dropper, ok := r.Credentials.(SeederDropper)
			if !ok {
				result.Status = "failed"
				result.Err = fmt.Errorf("dropping seeder role for stack %q is not supported by the configured credentials", stack.Name)
				return result
			}
			notes, err = dropper.DropSeeder(ctx, plane, account, stack)
			result.Notes = append(result.Notes, notes...)
			if err != nil {
				result.Status = "failed"
				result.Err = err
				return result
			}
		}
	}
	return result
}

func (r *Runner) prepareStack(ctx context.Context, stack manifest.Stack, plane, account string) (driver.Backend, map[string]string, values.Values, error, bool) {
	loaded, err := r.Resolver.Resolve(ctx, stack, values.LoadContext{Root: r.Manifest.Dir, Plane: plane, Account: account})
	if err != nil {
		return driver.Backend{}, nil, nil, err, true
	}
	if errs := values.ValidateValues(loaded, r.Manifest.RulesForStack(stack.Name)); len(errs) > 0 {
		return driver.Backend{}, nil, nil, &errs, true
	}
	backend, env, err := r.buildBackendEnv(ctx, stack, plane, account, loaded, true)
	if err != nil {
		return driver.Backend{}, nil, nil, err, false
	}
	return backend, env, loaded, nil, false
}

func (r *Runner) prepareBackend(ctx context.Context, stack manifest.Stack, plane, account string) (driver.Backend, map[string]string, error) {
	backend, env, err := r.buildBackendEnv(ctx, stack, plane, account, values.Values{}, false)
	if err != nil {
		return backend, env, err
	}
	if err := r.probe(ctx, backend); err != nil {
		return backend, env, err
	}
	return backend, env, nil
}

func (r *Runner) buildBackendEnv(ctx context.Context, stack manifest.Stack, plane, account string, loaded values.Values, complete bool) (driver.Backend, map[string]string, error) {
	built, err := inject.BuildWithCompleteness(r.Manifest, stack, loaded, plane, account, complete)
	if err != nil {
		return driver.Backend{}, nil, err
	}
	overlay, err := r.Credentials.For(ctx, plane, stack)
	if err != nil {
		return built.Backend, built.Env, err
	}
	maps.Copy(built.Env, overlay)
	return built.Backend, built.Env, nil
}

func (r *Runner) runComposeWork(
	ctx context.Context,
	item manifest.Component,
	verb string,
	env map[string]string,
	result Result,
) Result {
	snapshot, err := r.Compose.Inspect(ctx, item, env)
	if err != nil {
		result.Status = "failed"
		result.Err = err
		return result
	}
	decision := plan.Decide(snapshot.Services, snapshot.Actual)
	result.Detail = decision.Detail(verb)
	switch verb {
	case "plan":
		result.Status = "planned"
		return result
	case "destroy":
		if !decision.HasContainers {
			result.Status = "skipped"
			result.Detail = "nothing running"
			return result
		}
		executed, err := r.Compose.Destroy(ctx, item, env)
		return finish(result, executed, err, verb)
	default:
		if !decision.ForceRecreate && len(decision.Start) == 0 {
			result.Status = "skipped"
			return result
		}
		phase := &phaseTracker{runner: r, component: item.ID}
		opts := driver.ComponentOptions{Services: decision.Start, ForceRecreate: decision.ForceRecreate, OnOutput: phase.observe}
		executed, err := r.Compose.Apply(ctx, item, env, opts)
		result = finish(result, executed, err, verb)
		if result.Status == "failed" {
			if label := classifyComposeFailure(executed); label != "" {
				result.Detail = label
				result.Err = errors.New(label)
			}
		}
		return result
	}
}

type phaseTracker struct {
	runner    *Runner
	component string
	mu        sync.Mutex
	last      string
}

func (p *phaseTracker) observe(line string) {
	word := ""
	switch {
	case strings.Contains(line, "Building"):
		word = "building"
	case strings.Contains(line, "Pulling"):
		word = "pulling"
	default:
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if word == p.last {
		return
	}
	p.last = word
	p.runner.emit(Event{Type: "output", Component: p.component, Line: word})
}

func classifyComposeFailure(executed driver.Result) string {
	phase := ""
	for line := range strings.SplitSeq(executed.Stderr+"\n"+executed.Stdout, "\n") {
		switch {
		case strings.Contains(line, "Building"):
			phase = "building"
		case strings.Contains(line, "Built"):
			phase = ""
		case strings.Contains(line, "Pulling"):
			phase = "pulling"
		case strings.Contains(line, "Pulled"):
			phase = ""
		}
	}
	switch phase {
	case "building":
		return "build failed"
	case "pulling":
		return "pull failed"
	}
	return ""
}

func exitError(verb string, executed driver.Result) error {
	if tail := stderrTail(executed.Stderr); tail != "" {
		return fmt.Errorf("%s exited %d: %s", verb, executed.ExitCode, tail)
	}
	return fmt.Errorf("%s exited %d", verb, executed.ExitCode)
}

func stderrTail(s string) string {
	return driver.StderrTail(s)
}

func finish(result Result, executed driver.Result, err error, verb string) Result {
	result.Driver = executed
	if err != nil {
		result.Status = "failed"
		result.Err = err
		return result
	}
	if executed.ExitCode != 0 {
		result.Status = "failed"
		result.Err = exitError(verb, executed)
		return result
	}
	result.Status = statusFor(verb)
	return result
}

func (r *Runner) stackNamed(name string) (manifest.Stack, bool) {
	for _, stack := range r.Manifest.Stacks {
		if stack.Name == name {
			return stack, true
		}
	}
	return manifest.Stack{}, false
}

func statusFor(verb string) string {
	switch verb {
	case "plan":
		return "planned"
	case "apply":
		return "applied"
	default:
		return "destroyed"
	}
}
