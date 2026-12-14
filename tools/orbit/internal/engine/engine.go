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
	RemoveLocalSnapshots(plane, slug string) (int, error)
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

	// approveMu/approveSeen dedupe one-shot approvals per run: parallel
	// work units for one stack (e.g. infra Terraform + mongo compose on
	// floci) share a single confirmation. Reset at the start of Run.
	approveMu   sync.Mutex
	approveSeen map[string]error

	// cleanupMu/cleanupSeen dedupe destroy cleanup per stack per run
	// for stacks whose work is compose-only on this plane, and
	// composeCleanupStacks marks those stacks. Reset in Run.
	cleanupMu            sync.Mutex
	cleanupSeen          map[string]*cleanupCall
	composeCleanupStacks map[string]bool
}

type cleanupOutcome struct {
	cleanup          CleanupOutcome
	purgedVersions   int
	localSnapshots   int
	stateAlreadyGone bool
	err              error
}

type cleanupCall struct {
	done    chan struct{}
	outcome cleanupOutcome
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
	// Cleanup records per-step destroy cleanup outcomes ("ok" or the
	// step's error text; "" when the step was not requested) so UIs can
	// attribute failures to the right step instead of guessing.
	Cleanup CleanupOutcome
}

type CleanupOutcome struct {
	LocalSnapshots string
	ForceDelete    string
	Purge          string
	DropSeeder     string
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
	Ch  chan<- Event
	Ctx context.Context
}

type genContextKey struct{}

// WithGen returns a context carrying a consumer's run generation.
// Progress events emitted under it are stamped with that generation at
// emission time, so stale events from a superseded run stay droppable.
func WithGen(ctx context.Context, gen int) context.Context {
	return context.WithValue(ctx, genContextKey{}, gen)
}

func genFromContext(ctx context.Context) int {
	if ctx == nil {
		return 0
	}
	gen, _ := ctx.Value(genContextKey{}).(int)
	return gen
}

func (c ChannelProgress) Send(event Event) {
	if c.Ch == nil {
		return
	}
	if gen := genFromContext(c.Ctx); gen != 0 {
		event.Gen = gen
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
	if c.Ctx != nil {
		select {
		case c.Ch <- event:
		case <-c.Ctx.Done():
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
	r.approveMu.Lock()
	r.approveSeen = map[string]error{}
	r.approveMu.Unlock()
	// Refresh unconditionally: the progress context carries this
	// run's generation and cancellation. Keeping a previous run's
	// (typically cancelled) context would stamp stale generations
	// onto every event and randomly drop lifecycle events.
	if cp, ok := r.Progress.(ChannelProgress); ok {
		cp.Ctx = ctx
		r.Progress = cp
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

	works, err := groupWork(r.Manifest, ordered, plane)
	if err != nil {
		return nil, err
	}
	r.initCleanupTracking(works, plane)
	if verb == "destroy" && (runOpts.Destroy.PurgeState || runOpts.Destroy.DropSeeder || runOpts.Destroy.ForceDelete) {
		// A stack counts as wholly selected when its Terraform work is
		// untargeted. Compose-substituted works on non-dev planes ride
		// along with that work; on their own they never satisfy the guard.
		whole := map[string]bool{}
		for _, item := range works {
			if len(item.targets) == 0 && !useCompose(r.Manifest, item.component, plane) {
				whole[item.component.Stack] = true
			}
		}
		for _, item := range works {
			if len(item.targets) == 0 {
				continue
			}
			if plane != "dev" && useCompose(r.Manifest, item.component, plane) && whole[item.component.Stack] {
				continue
			}
			return nil, fmt.Errorf("--purge-state needs the whole %q stack", item.component.Stack)
		}
	}
	return r.runLevels(ctx, graph, works, plane, verb, account, runOpts)
}

func (r *Runner) validateWiring(components []manifest.Component, plane string) error {
	var missing []string
	if r.Manifest == nil {
		missing = append(missing, "Manifest")
	} else if len(r.Manifest.Planes) > 0 {
		if _, ok := r.Manifest.Planes[plane]; !ok {
			return fmt.Errorf("unknown plane %q (not declared in the manifest)", plane)
		}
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
		if useCompose(r.Manifest, item, plane) {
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
	emitDone := func(result Result, aliases []string) {
		r.emit(Event{Type: "done", Result: result})
		for _, alias := range aliases {
			copy := result
			copy.Component = alias
			r.emit(Event{Type: "done", Result: copy})
		}
	}
	appendSkipped := func(from int, reason error) {
		for li := from; li < len(levels); li++ {
			for _, index := range levels[li] {
				result := Result{Component: works[index].component.ID, Status: "skipped", Err: reason}
				results = append(results, result)
				emitDone(result, works[index].aliases)
				for _, alias := range works[index].aliases {
					copy := result
					copy.Component = alias
					results = append(results, copy)
				}
			}
		}
	}
	for levelIndex, level := range levels {
		if err := ctx.Err(); err != nil {
			appendSkipped(levelIndex, err)
			stampStackCleanup(results)
			return results, nil
		}
		var ids []string
		for _, index := range level {
			ids = append(ids, works[index].component.ID)
			ids = append(ids, works[index].aliases...)
		}
		if len(ids) > 0 {
			r.emit(Event{Type: "start", Components: ids})
		}
		levelResults := make([]Result, len(level))
		var wg sync.WaitGroup
		for slot, index := range level {
			wg.Add(1)
			go func() {
				defer wg.Done()
				result := r.runWork(ctx, works[index].component, plane, verb, account, works[index].targets, runOpts)
				levelResults[slot] = result
				// Report completion as soon as this unit finishes,
				// not when the slowest unit in the level does.
				emitDone(result, works[index].aliases)
			}()
		}
		wg.Wait()
		failed := false
		for slot, index := range level {
			result := levelResults[slot]
			results = append(results, result)
			for _, alias := range works[index].aliases {
				copy := result
				copy.Component = alias
				results = append(results, copy)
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
			appendSkipped(levelIndex+1, fmt.Errorf("skipped because an earlier component failed"))
			stampStackCleanup(results)
			return results, nil
		}
	}
	stampStackCleanup(results)
	// Callers must inspect per-component Results: a failed component does
	// not make Run itself return an error.
	return results, nil
}

// initCleanupTracking records which stacks have no Terraform work on
// this plane, so their compose work owns destroy cleanup instead.
func (r *Runner) initCleanupTracking(works []work, plane string) {
	tfStacks := map[string]bool{}
	for _, item := range works {
		if !useCompose(r.Manifest, item.component, plane) {
			tfStacks[item.component.Stack] = true
		}
	}
	owned := map[string]bool{}
	for _, item := range works {
		if useCompose(r.Manifest, item.component, plane) && !tfStacks[item.component.Stack] {
			owned[item.component.Stack] = true
		}
	}
	r.cleanupMu.Lock()
	r.composeCleanupStacks = owned
	r.cleanupSeen = map[string]*cleanupCall{}
	r.cleanupMu.Unlock()
}

// stampStackCleanup propagates the one cleanup outcome a stack's
// owning work recorded onto every sibling result of that stack, so
// phase attribution does not depend on which component ran cleanup.
func stampStackCleanup(results []Result) {
	owners := map[string]int{}
	for i := range results {
		if results[i].Stack == "" {
			continue
		}
		c := results[i].Cleanup
		if c.ForceDelete == "" && c.Purge == "" && c.DropSeeder == "" && c.LocalSnapshots == "" {
			continue
		}
		if _, ok := owners[results[i].Stack]; !ok {
			owners[results[i].Stack] = i
		}
	}
	for i := range results {
		ownerIndex, ok := owners[results[i].Stack]
		if !ok || ownerIndex == i {
			continue
		}
		owner := results[ownerIndex]
		results[i].Cleanup = owner.Cleanup
		results[i].StateAlreadyGone = owner.StateAlreadyGone
		if owner.PurgedVersions > results[i].PurgedVersions {
			results[i].PurgedVersions = owner.PurgedVersions
		}
		if owner.LocalSnapshotsRemoved > results[i].LocalSnapshotsRemoved {
			results[i].LocalSnapshotsRemoved = owner.LocalSnapshotsRemoved
		}
	}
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
		if useLayers && works[i].component.Layer != "observability" {
			// Observability is independent: it neither depends on nor blocks
			// the infra -> secrets -> deployment chain.
			rank := component.LayerRank(works[i].component.Layer)
			for j := range works {
				if j != i && works[j].component.Layer != "observability" && component.LayerRank(works[j].component.Layer) < rank && !seen[j] {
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

// approveOnce consumes a stack's one-shot confirmation at most once per
// run, so parallel work units for the same stack share the grant.
func (r *Runner) approveOnce(ctx context.Context, verb, plane string, stack manifest.Stack) error {
	key := verb + "\x00" + plane + "\x00" + stack.Name
	r.approveMu.Lock()
	defer r.approveMu.Unlock()
	if r.approveSeen == nil {
		r.approveSeen = map[string]error{}
	}
	if err, ok := r.approveSeen[key]; ok {
		return err
	}
	err := r.Approver.ApproveVerb(ctx, verb, plane, stack)
	r.approveSeen[key] = err
	return err
}

// useCompose reports whether a component runs via its Docker compose
// twin on this plane: always on dev, otherwise when Terraform cannot
// run any of its resources there (e.g. Atlas-backed mongo on floci).
func useCompose(m *manifest.Manifest, item manifest.Component, plane string) bool {
	if item.Compose == "" {
		return false
	}
	if plane == "dev" {
		return true
	}
	if m == nil {
		return false
	}
	return len(item.Resources) > 0 && len(manifest.ResourcesForPlane(m, item.Resources, plane)) == 0
}

func groupWork(m *manifest.Manifest, ordered []manifest.Component, plane string) ([]work, error) {
	groups := make([]work, 0, len(ordered))
	byKey := map[string]int{}
	for _, item := range ordered {
		if len(item.Planes) > 0 && !slices.Contains(item.Planes, plane) {
			groups = append(groups, work{component: item, components: []manifest.Component{item}})
			continue
		}
		key := item.Stack
		if useCompose(m, item, plane) {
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
		targets, err := targetsFor(m, groups[i].components, plane)
		if err != nil {
			return nil, err
		}
		groups[i].targets = targets
	}
	return groups, nil
}

func targetsFor(m *manifest.Manifest, selected []manifest.Component, plane string) ([]string, error) {
	modules := map[string]bool{}
	for _, component := range selected {
		for module := range modulesFor(m, component) {
			modules[module] = true
		}
	}
	if len(modules) == 0 {
		// An empty target set means "whole stack". That is only safe when
		// every selected resource is values-shaped by design; a resource
		// type with no module mapping would silently widen a targeted
		// operation to the whole stack.
		for _, component := range selected {
			for _, resource := range component.Resources {
				schema, ok := m.Schema.Resources[resource.Type]
				if !ok || schema.TFVarShape != "values" {
					return nil, fmt.Errorf("component %q resource type %q has no module mapping; refusing to widen to whole %q stack", component.ID, resource.Type, component.Stack)
				}
			}
		}
		return nil, nil
	}
	// The full set is what Terraform will run for this stack on this
	// plane: components substituted to compose and resources the plane
	// does not support (e.g. Atlas on floci) never join it.
	full := map[string]bool{}
	for _, component := range m.Components {
		if component.Stack != selected[0].Stack || useCompose(m, component, plane) {
			continue
		}
		probe := component
		probe.Resources = manifest.ResourcesForPlane(m, component.Resources, plane)
		for module := range modulesFor(m, probe) {
			full[module] = true
		}
	}
	if maps.Equal(modules, full) {
		return nil, nil
	}
	return slices.Sorted(maps.Keys(modules)), nil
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

	// A destroy with no ledger has nothing to destroy: probe before
	// creating anything (bucket, session) so the cleanup below reports
	// already-gone instead of deleting artifacts created moments ago.
	// A probe or status failure leaves the ledger unknown rather than
	// absent: terraform must not run blind against an unreachable
	// endpoint, but cleanup still runs below.
	ledgerAbsent := false
	ledgerUnknown := false
	var probeBackend driver.Backend
	var probeEnv map[string]string
	if verb == "destroy" && !useCompose(r.Manifest, item, plane) {
		pb, pe, perr := r.prepareBackend(ctx, stack, plane, account)
		probeBackend, probeEnv = pb, pe
		if perr != nil {
			ledgerUnknown = true
		} else if status, serr := r.Store.Status(ctx, plane, stack.Slug, pb, pe); serr != nil {
			ledgerUnknown = true
		} else if !status.LedgerPresent {
			ledgerAbsent = true
		}
	}

	backend, env, loaded, err, skip := r.prepareStack(ctx, stack, plane, account)
	if err != nil {
		if !(verb == "destroy" && (ledgerAbsent || ledgerUnknown)) {
			result.Status = "failed"
			if skip {
				result.Status = "skipped"
			}
			result.Err = err
			return result
		}
		backend, env = probeBackend, probeEnv
	}

	// Consume the one-shot confirmation only after validation and
	// prechecks pass, immediately before anything mutates.
	if verb != "plan" {
		if r.Approver == nil {
			result.Status = "failed"
			result.Err = fmt.Errorf("confirmation approval is not wired for %s on stack %q", verb, stack.Name)
			return result
		}
		if err := r.approveOnce(ctx, verb, plane, stack); err != nil {
			result.Status = "failed"
			result.Err = err
			return result
		}
	}

	if useCompose(r.Manifest, item, plane) {
		return r.runComposeWork(ctx, item, verb, env, result, stack, plane, account, backend, runOpts)
	}
	if !ledgerAbsent && !ledgerUnknown {
		if err := r.Ensurer.Ensure(ctx, plane, backend, env); err != nil {
			result.Status = "failed"
			result.Err = err
			return result
		}
	}
	skipRestore := false
	if backend.Endpoint != "" && r.Verifier != nil && hasSecretsResources(r.Manifest, stack) {
		if status, err := r.Store.Status(ctx, plane, stack.Slug, backend, env); err == nil {
			if verb == "destroy" {
				ledgerUnknown = false
				ledgerAbsent = !status.LedgerPresent
			}
			if !status.LedgerPresent {
				ledgerAbsent = true
				if empty, perr := r.Verifier.LiveEmpty(ctx, plane, stack, backend, env); perr == nil && empty {
					skipRestore = true
				}
			}
		} else if verb == "destroy" && !ledgerAbsent {
			ledgerUnknown = true
		}
	} else if verb == "destroy" {
		if status, err := r.Store.Status(ctx, plane, stack.Slug, backend, env); err == nil {
			ledgerUnknown = false
			ledgerAbsent = !status.LedgerPresent
		} else if !ledgerAbsent {
			ledgerUnknown = true
		}
	}
	if verb == "destroy" && (ledgerAbsent || ledgerUnknown) {
		skipRestore = true
	}
	var notes []string
	if !skipRestore {
		r.emit(Event{Type: "phase", Component: item.ID, Line: "working…"})
		var err error
		notes, err = r.Store.Restore(ctx, plane, stack.Slug, backend, env)
		result.Notes = append(result.Notes, notes...)
		if err != nil {
			result.Status = "failed"
			result.Err = err
			return result
		}
		r.emit(Event{Type: "phase", Component: item.ID, Line: "ledger checked"})
	} else {
		r.emit(Event{Type: "phase", Component: item.ID, Line: "ledger checked"})
	}
	opts := driver.Options{Backend: backend, Env: env, Targets: targets}
	var executed driver.Result
	switch verb {
	case "plan":
		executed, err = r.Driver.Plan(ctx, stack, opts)
	case "apply":
		var guardNotes []string
		executed, guardNotes, err = r.planGuardedApply(ctx, stack, opts)
		result.Notes = append(result.Notes, guardNotes...)
		if err != nil {
			result.Status = "failed"
			result.Err = err
			return result
		}
	default:
		if ledgerAbsent || ledgerUnknown {
			executed = driver.Result{}
		} else {
			executed, err = r.Driver.Destroy(ctx, stack, opts)
		}
	}
	result = finish(result, executed, err, verb)
	if result.Status == "applied" {
		notes, err = r.Store.Snapshot(ctx, plane, stack.Slug, backend, env)
		for _, note := range notes {
			if strings.HasPrefix(note, "note: saved local state snapshot") {
				continue
			}
			result.Notes = append(result.Notes, note)
		}
		if err != nil {
			result.Status = "failed"
			result.Err = err
		} else {
			r.emit(Event{Type: "phase", Component: item.ID, Line: "snapshot saved"})
			if r.Outputs != nil {
				r.Outputs.Invalidate(stack.Name)
			}
		}
	}
	if result.Status == "applied" && r.Auditor != nil && stack.IsObservability() {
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
			if matched == 0 && len(rows) > 0 {
				result.Status = "failed"
				result.Err = fmt.Errorf("secrets verification matched 0 keys for stack %q", stack.Name)
			} else {
				result.Detail = fmt.Sprintf("verified — %d keys matched", matched)
			}
		}
	}
	if verb == "destroy" && result.Status == "destroyed" {
		r.runDestroyCleanup(ctx, plane, account, stack, backend, env, runOpts, &result)
	}
	if verb == "destroy" && result.Status == "destroyed" {
		switch {
		case ledgerAbsent:
			result.Status = "skipped"
		case ledgerUnknown:
			if runOpts.Destroy.PurgeState && result.Cleanup.Purge == "ok" && result.StateAlreadyGone {
				result.Status = "skipped"
			} else {
				result.Status = "failed"
				result.Err = errors.Join(result.Err, fmt.Errorf("state ledger for stack %q could not be verified; terraform destroy was not run", stack.Name))
			}
		}
	}
	return result
}

// runDestroyCleanup runs the requested destroy cleanup steps in
// order. Each step is independent: record failures and keep going so
// one failure never silently skips the remaining requested steps.
func (r *Runner) runDestroyCleanup(ctx context.Context, plane, account string, stack manifest.Stack, backend driver.Backend, env map[string]string, runOpts RunOptions, result *Result) {
	var cleanupErrs []error
	if runOpts.Destroy.ForceDelete {
		if backend.Endpoint != "" {
			result.Cleanup.ForceDelete = "skipped"
			result.Notes = append(result.Notes, "note: --force-delete has no effect on the emulator (0-day recovery window)")
		} else if r.Forcer == nil {
			result.Cleanup.ForceDelete = fmt.Sprintf("force-delete is not wired for stack %q", stack.Name)
			cleanupErrs = append(cleanupErrs, fmt.Errorf("force-delete is not wired for stack %q", stack.Name))
		} else {
			result.Cleanup.ForceDelete = "ok"
			for _, name := range secretBlobNames(r.Manifest, stack) {
				ran, ferr := r.Forcer.ForceDelete(ctx, plane, backend, env, name)
				result.Notes = append(result.Notes, ran...)
				if ferr != nil {
					if result.Cleanup.ForceDelete == "ok" {
						result.Cleanup.ForceDelete = ferr.Error()
					}
					cleanupErrs = append(cleanupErrs, fmt.Errorf("force-delete %s: %w", name, ferr))
				}
			}
		}
	}
	if runOpts.Destroy.PurgeState {
		outcome, perr := r.Store.Purge(ctx, plane, stack.Slug, backend, env)
		result.Notes = append(result.Notes, outcome.Notes...)
		result.PurgedVersions = outcome.Versions
		result.LocalSnapshotsRemoved += outcome.LocalSnapshots
		result.StateAlreadyGone = outcome.AlreadyGone
		if perr != nil {
			result.Cleanup.Purge = perr.Error()
			cleanupErrs = append(cleanupErrs, fmt.Errorf("purge state: %w", perr))
		} else {
			result.Cleanup.Purge = "ok"
		}
	}
	// Destroy leaves no local state behind: drop every local snapshot
	// so a later restore cannot resurrect destroyed resources. A
	// missing ledger is then simply an empty stack, recreated on
	// demand by the next run.
	removed, rerr := r.Store.RemoveLocalSnapshots(plane, stack.Slug)
	result.LocalSnapshotsRemoved += removed
	if removed > 0 {
		result.Notes = append(result.Notes, fmt.Sprintf("removed %d local snapshots for %s/%s", removed, stack.Slug, plane))
	}
	if rerr != nil {
		result.Cleanup.LocalSnapshots = rerr.Error()
		cleanupErrs = append(cleanupErrs, fmt.Errorf("remove local snapshots: %w", rerr))
	} else {
		result.Cleanup.LocalSnapshots = "ok"
	}
	if runOpts.Destroy.DropSeeder {
		dropper, ok := r.Credentials.(SeederDropper)
		if !ok {
			result.Cleanup.DropSeeder = fmt.Sprintf("dropping seeder role for stack %q is not supported by the configured credentials", stack.Name)
			cleanupErrs = append(cleanupErrs, fmt.Errorf("dropping seeder role for stack %q is not supported by the configured credentials", stack.Name))
		} else {
			notes, derr := dropper.DropSeeder(ctx, plane, account, stack)
			result.Notes = append(result.Notes, notes...)
			if derr != nil {
				result.Cleanup.DropSeeder = derr.Error()
				cleanupErrs = append(cleanupErrs, fmt.Errorf("drop seeder: %w", derr))
			} else if seederAlreadyGone(notes) {
				result.Cleanup.DropSeeder = "already gone"
			} else {
				result.Cleanup.DropSeeder = "ok"
			}
		}
	}
	if len(cleanupErrs) > 0 {
		result.Status = "failed"
		result.Err = errors.Join(cleanupErrs...)
	}
}

// composeDestroyCleanup runs destroy cleanup for stacks whose work on
// this plane is compose-only (no Terraform sibling owns it), exactly
// once per stack; parallel siblings wait and share the outcome.
func (r *Runner) composeDestroyCleanup(ctx context.Context, plane, account string, stack manifest.Stack, backend driver.Backend, env map[string]string, runOpts RunOptions, result Result) Result {
	r.cleanupMu.Lock()
	if !r.composeCleanupStacks[stack.Name] {
		r.cleanupMu.Unlock()
		return result
	}
	if r.cleanupSeen == nil {
		r.cleanupSeen = map[string]*cleanupCall{}
	}
	if call, ok := r.cleanupSeen[stack.Name]; ok {
		r.cleanupMu.Unlock()
		select {
		case <-call.done:
		case <-ctx.Done():
			return result
		}
		result.Cleanup = call.outcome.cleanup
		result.PurgedVersions = call.outcome.purgedVersions
		result.LocalSnapshotsRemoved = call.outcome.localSnapshots
		result.StateAlreadyGone = call.outcome.stateAlreadyGone
		if call.outcome.err != nil {
			result.Status = "failed"
			result.Err = call.outcome.err
		}
		return result
	}
	call := &cleanupCall{done: make(chan struct{})}
	r.cleanupSeen[stack.Name] = call
	r.cleanupMu.Unlock()

	r.runDestroyCleanup(ctx, plane, account, stack, backend, env, runOpts, &result)
	call.outcome = cleanupOutcome{
		cleanup:          result.Cleanup,
		purgedVersions:   result.PurgedVersions,
		localSnapshots:   result.LocalSnapshotsRemoved,
		stateAlreadyGone: result.StateAlreadyGone,
		err:              result.Err,
	}
	close(call.done)
	return result
}

func seederAlreadyGone(notes []string) bool {
	for _, note := range notes {
		if strings.HasPrefix(note, "seeder role ") && strings.HasSuffix(note, " already gone") {
			return true
		}
	}
	return false
}

// planGuardedApply plans to a saved plan file, guard-checks that exact
// plan, and applies the saved file — never a fresh re-plan.
func (r *Runner) planGuardedApply(ctx context.Context, stack manifest.Stack, opts driver.Options) (driver.Result, []string, error) {
	planFile, err := os.CreateTemp("", "orbit-plan-*.tfplan")
	if err != nil {
		return driver.Result{}, nil, fmt.Errorf("create saved plan file: %w", err)
	}
	planPath := planFile.Name()
	planFile.Close()
	defer os.Remove(planPath)
	opts.PlanOut = planPath

	planned, err := r.Driver.Plan(ctx, stack, opts)
	if err != nil {
		return driver.Result{}, nil, err
	}
	if planned.ExitCode != 0 {
		return planned, nil, exitError("plan", planned)
	}
	if planned.Truncated {
		return planned, nil, fmt.Errorf("plan output was truncated; refusing to guard or apply an incompletely observed plan")
	}
	if info, err := os.Stat(planPath); err != nil || info.Size() == 0 {
		return planned, nil, fmt.Errorf("plan did not write a saved plan file; refusing to apply an unguarded re-plan")
	}
	notes, err := r.Guard.Check(ctx, stack, opts.Env, planned.Stdout)
	if err != nil {
		return planned, notes, err
	}
	executed, err := r.Driver.Apply(ctx, stack, opts)
	return executed, notes, err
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
		if complete {
			return built.Backend, built.Env, err
		}
		// Status reads degrade to the un-overlaid env (ambient or
		// emulator credentials) instead of failing outright when no
		// seeder session exists, e.g. after a drop-seeder destroy.
	} else {
		maps.Copy(built.Env, overlay)
	}
	return built.Backend, built.Env, nil
}

func (r *Runner) runComposeWork(
	ctx context.Context,
	item manifest.Component,
	verb string,
	env map[string]string,
	result Result,
	stack manifest.Stack,
	plane, account string,
	backend driver.Backend,
	runOpts RunOptions,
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
			return r.composeDestroyCleanup(ctx, plane, account, stack, backend, env, runOpts, result)
		}
		executed, err := r.Compose.Destroy(ctx, item, env)
		result = finish(result, executed, err, verb)
		if result.Status == "destroyed" {
			result = r.composeDestroyCleanup(ctx, plane, account, stack, backend, env, runOpts, result)
		}
		return result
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
				result.Err = fmt.Errorf("%s: %w", label, result.Err)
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
	if r.Manifest == nil {
		return manifest.Stack{}, false
	}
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
