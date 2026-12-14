package cli

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"

	"golang.org/x/term"

	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/engine"
	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/manifest"
)

type Runner interface {
	Run(ctx context.Context, components []manifest.Component, plane, verb, account string, opts ...engine.RunOptions) ([]engine.Result, error)
}

type Carrier interface {
	Check(ctx context.Context, stacks []manifest.Stack, plane string) (account, serial string, needsToken bool, err error)
	Prepare(ctx context.Context, stacks []manifest.Stack, plane, account, serial, token string) error
	PrepareSessionOnly(ctx context.Context, stacks []manifest.Stack, plane, account, serial, token string) error
	Clear(ctx context.Context, stacks []manifest.Stack, plane, account string) ([]string, error)
	Refresh(ctx context.Context, stacks []manifest.Stack, plane, account, serial, token string) ([]string, error)
}

type Preflight interface {
	Check(ctx context.Context, stacks []manifest.Stack, plane, account string) ([]string, error)
}

type StateOps interface {
	StateStatus(ctx context.Context, plane, account string, stacks []manifest.Stack) ([]engine.StackState, error)
	BackupState(ctx context.Context, plane, account, stackName string) ([]string, error)
	RestoreState(ctx context.Context, plane, account, stackName, path string, force bool) ([]string, error)
	RecoverState(ctx context.Context, plane, account, stackName string) ([]string, error)
	VerifyState(ctx context.Context, plane, account, stackName string) ([]string, error)
	DropSeederState(ctx context.Context, plane, account, stackName string) ([]string, error)
}

type Approval interface {
	NeedsConfirmation(plane string, stack manifest.Stack) bool
	ConfirmFor(verb, plane string, stacks []manifest.Stack)
}

type Deps struct {
	Manifest  *manifest.Manifest
	Runner    Runner
	Carrier   Carrier
	Preflight Preflight
	State     StateOps
	Approval  Approval
	Stdout    io.Writer
	Stderr    io.Writer
	Stdin     io.Reader
	Env       func(string) string
}

const usage = `orbit — headless mode (no arguments starts the TUI)

verbs:
  plan|apply|destroy [--plane floci|aws|dev] [--yes] [--purge-state] [--drop-seeder] [--force-delete] <component|stack>...
  check [--plane floci|aws|dev]
  verify [--plane floci|aws|dev] <component|stack>...
  state status|backup|restore|recover [--plane floci|aws|dev] [--yes] [--file path] [--force] <component|stack>...
  session clear|refresh [--plane floci|aws|dev] <component|stack>...
  drop-seeder [--plane floci|aws|dev] [--yes] <component|stack>...

apply on the aws plane (or the observability stack) requires --yes.
destroy, state recover and drop-seeder always require --yes.
destroy flags: --purge-state, --drop-seeder, --force-delete.
MFA token: ORBIT_MFA_TOKEN env, or prompted on stdin.
`

// PrintUsage writes the CLI usage text (used by main before a manifest exists).
func PrintUsage(w io.Writer) {
	fmt.Fprint(w, usage)
}

func Run(ctx context.Context, args []string, deps Deps) int {
	deps.defaults()
	if len(args) == 0 {
		fmt.Fprint(deps.Stderr, usage)
		return 2
	}
	for _, arg := range args {
		if arg == "--" {
			break
		}
		if arg == "--help" || arg == "-h" {
			fmt.Fprint(deps.Stdout, usage)
			return 0
		}
	}
	if deps.Manifest == nil {
		fmt.Fprintf(deps.Stderr, "error: manifest is not wired\n")
		return 2
	}
	switch args[0] {
	case "-h", "--help", "help":
		fmt.Fprint(deps.Stdout, usage)
		return 0
	case "plan", "apply", "destroy":
		return deps.runTerraformVerb(ctx, args[0], args[1:])
	case "check":
		return deps.runCheck(ctx, args[1:])
	case "verify":
		return deps.runVerify(ctx, args[1:])
	case "state":
		return deps.runState(ctx, args[1:])
	case "session":
		return deps.runSession(ctx, args[1:])
	case "drop-seeder":
		return deps.runDropSeeder(ctx, args[1:])
	default:
		fmt.Fprintf(deps.Stderr, "error: unknown verb %q\n\n%s", args[0], usage)
		return 2
	}
}

func (d *Deps) defaults() {
	if d.Stdout == nil {
		d.Stdout = os.Stdout
	}
	if d.Stderr == nil {
		d.Stderr = os.Stderr
	}
	if d.Stdin == nil {
		d.Stdin = os.Stdin
	}
	if d.Env == nil {
		d.Env = os.Getenv
	}
}

func (d *Deps) runTerraformVerb(ctx context.Context, verb string, args []string) int {
	strs, bools, positional, err := splitFlags(args, []string{"plane"}, []string{"yes", "purge-state", "drop-seeder", "force-delete"})
	if err != nil {
		return d.usageError(err)
	}
	plane := planeOf(strs)
	yes := bools["yes"]
	purge := bools["purge-state"]
	drop := bools["drop-seeder"]
	forceDelete := bools["force-delete"]
	if verb != "destroy" && (purge || drop || forceDelete) {
		return d.usageError(fmt.Errorf("--purge-state, --drop-seeder and --force-delete are only valid for destroy"))
	}
	components, stacks, err := d.resolve(positional)
	if err != nil {
		return d.usageError(err)
	}
	components, stacks = filterPlane(components, stacks, plane)
	if len(components) == 0 {
		return d.usageError(fmt.Errorf("no selected components apply to plane %q", plane))
	}
	if err := d.validatePlane(plane); err != nil {
		return d.usageError(err)
	}
	if verb == "destroy" && !yes {
		fmt.Fprintf(d.Stderr, "error: destroy on plane %q requires --yes confirmation\n", plane)
		return 2
	}
	if verb == "apply" && !yes && d.Approval != nil {
		for _, stack := range stacks {
			if d.Approval.NeedsConfirmation(plane, stack) {
				fmt.Fprintf(d.Stderr, "error: apply on plane %q requires --yes confirmation\n", plane)
				return 2
			}
		}
	}
	if yes && d.Approval != nil {
		d.Approval.ConfirmFor(verb, plane, stacks)
	}

	account, code := d.authenticate(ctx, stacks, plane, verb)
	if code != 0 {
		return code
	}
	if code := d.preflight(ctx, stacks, plane, account); code != 0 {
		return code
	}
	if d.Runner == nil {
		fmt.Fprintf(d.Stderr, "error: runner is not wired\n")
		return 1
	}
	opts := engine.RunOptions{Destroy: engine.DestroyOptions{
		PurgeState:  purge,
		DropSeeder:  drop,
		ForceDelete: forceDelete,
	}}
	results, runErr := d.Runner.Run(ctx, components, plane, verb, account, opts)
	return d.report(results, runErr)
}

func (d *Deps) runCheck(ctx context.Context, args []string) int {
	strs, _, positional, err := splitFlags(args, []string{"plane"}, nil)
	if err != nil {
		return d.usageError(err)
	}
	if len(positional) > 0 {
		return d.usageError(fmt.Errorf("check takes no targets, got %q", positional[0]))
	}
	if d.Carrier == nil {
		fmt.Fprintf(d.Stderr, "error: carrier is not wired\n")
		return 1
	}
	plane := planeOf(strs)
	if err := d.validatePlane(plane); err != nil {
		return d.usageError(err)
	}
	account, _, needsToken, err := d.Carrier.Check(ctx, d.Manifest.Stacks, plane)
	if err != nil {
		fmt.Fprintf(d.Stderr, "error: %v\n", err)
		return 1
	}
	note := fmt.Sprintf("carrier: account %s", account)
	if needsToken {
		note += " (MFA required on next run)"
	}
	fmt.Fprintln(d.Stdout, note)
	return d.preflight(ctx, d.Manifest.Stacks, plane, account)
}

func (d *Deps) runVerify(ctx context.Context, args []string) int {
	strs, _, positional, err := splitFlags(args, []string{"plane"}, nil)
	if err != nil {
		return d.usageError(err)
	}
	plane := planeOf(strs)
	components, stacks, err := d.resolve(positional)
	if err != nil {
		return d.usageError(err)
	}
	components, stacks = filterPlane(components, stacks, plane)
	if len(components) == 0 {
		return d.usageError(fmt.Errorf("no selected components apply to plane %q", plane))
	}
	if err := d.validatePlane(plane); err != nil {
		return d.usageError(err)
	}
	account, code := d.authenticate(ctx, stacks, plane, "")
	if code != 0 {
		return code
	}
	if d.State == nil {
		fmt.Fprintf(d.Stderr, "error: state operations are not wired\n")
		return 1
	}
	failed := false
	for _, stack := range stacks {
		notes, err := d.State.VerifyState(ctx, plane, account, stack.Name)
		d.printNotes(notes)
		if err != nil {
			fmt.Fprintf(d.Stderr, "error: %s: %v\n", stack.Name, err)
			failed = true
		}
	}
	if failed {
		return 1
	}
	return 0
}

func (d *Deps) runState(ctx context.Context, args []string) int {
	if len(args) == 0 {
		return d.usageError(fmt.Errorf("state requires a subcommand: status|backup|restore|recover"))
	}
	sub, rest := args[0], args[1:]
	switch sub {
	case "status", "backup", "restore", "recover":
	default:
		return d.usageError(fmt.Errorf("unknown state subcommand %q", sub))
	}
	strs, bools, positional, err := splitFlags(rest, []string{"plane", "file"}, []string{"force", "yes"})
	if err != nil {
		return d.usageError(err)
	}
	plane := planeOf(strs)
	file, hasFile := strs["file"]
	force := bools["force"]
	yes := bools["yes"]
	if sub != "restore" && (hasFile || force) {
		return d.usageError(fmt.Errorf("--file and --force are only valid for state restore"))
	}
	if sub == "restore" && (!hasFile || file == "") {
		return d.usageError(fmt.Errorf("state restore requires --file <path>"))
	}
	if sub != "recover" && yes {
		return d.usageError(fmt.Errorf("--yes is only valid for state recover"))
	}
	components, stacks, err := d.resolve(positional)
	if err != nil {
		return d.usageError(err)
	}
	components, stacks = filterPlane(components, stacks, plane)
	if len(components) == 0 {
		return d.usageError(fmt.Errorf("no selected components apply to plane %q", plane))
	}
	if err := d.validatePlane(plane); err != nil {
		return d.usageError(err)
	}
	if sub == "recover" {
		if !yes {
			return d.usageError(fmt.Errorf("state recover on plane %q requires --yes confirmation", plane))
		}
		if d.Approval != nil {
			d.Approval.ConfirmFor("recover", plane, stacks)
		}
	}
	account, code := d.authenticate(ctx, stacks, plane, "")
	if code != 0 {
		return code
	}
	if d.State == nil {
		fmt.Fprintf(d.Stderr, "error: state operations are not wired\n")
		return 1
	}

	switch sub {
	case "status":
		views, err := d.State.StateStatus(ctx, plane, account, stacks)
		if err != nil {
			fmt.Fprintf(d.Stderr, "error: %v\n", err)
			return 1
		}
		failed := false
		for _, view := range views {
			if view.Err != "" {
				failed = true
				fmt.Fprintf(d.Stderr, "%s error: %s\n", view.Slug, strings.ReplaceAll(view.Err, "\n", "\n  "))
				continue
			}
			ledger := "EMPTY"
			if view.LedgerPresent {
				ledger = "present"
			}
			fmt.Fprintf(d.Stdout, "%s ledger %s %s/%s\n", view.Slug, ledger, view.Bucket, view.Key)
			for _, snapshot := range view.Snapshots {
				marker := ""
				if snapshot.Latest {
					marker = " [latest]"
				}
				fmt.Fprintf(d.Stdout, "  snapshot: %s (serial %d, saved %s)%s\n", snapshot.Path, snapshot.Serial, snapshot.SavedAt, marker)
			}
		}
		if failed {
			return 1
		}
		return 0
	case "backup":
		return d.forEachStack(stacks, func(stack manifest.Stack) ([]string, error) {
			return d.State.BackupState(ctx, plane, account, stack.Name)
		})
	case "restore":
		return d.forEachStack(stacks, func(stack manifest.Stack) ([]string, error) {
			return d.State.RestoreState(ctx, plane, account, stack.Name, file, force)
		})
	case "recover":
		return d.forEachStack(stacks, func(stack manifest.Stack) ([]string, error) {
			return d.State.RecoverState(ctx, plane, account, stack.Name)
		})
	}
	return 2
}

func (d *Deps) runSession(ctx context.Context, args []string) int {
	if len(args) == 0 {
		return d.usageError(fmt.Errorf("session requires a subcommand: clear|refresh"))
	}
	sub, rest := args[0], args[1:]
	switch sub {
	case "clear", "refresh":
	default:
		return d.usageError(fmt.Errorf("unknown session subcommand %q", sub))
	}
	strs, _, positional, err := splitFlags(rest, []string{"plane"}, nil)
	if err != nil {
		return d.usageError(err)
	}
	plane := planeOf(strs)
	components, stacks, err := d.resolve(positional)
	if err != nil {
		return d.usageError(err)
	}
	components, stacks = filterPlane(components, stacks, plane)
	if len(components) == 0 {
		return d.usageError(fmt.Errorf("no selected components apply to plane %q", plane))
	}
	if err := d.validatePlane(plane); err != nil {
		return d.usageError(err)
	}
	if d.Carrier == nil {
		fmt.Fprintf(d.Stderr, "error: carrier is not wired\n")
		return 1
	}

	if sub == "clear" {
		account, _, _, err := d.Carrier.Check(ctx, stacks, plane)
		if err != nil {
			fmt.Fprintf(d.Stderr, "error: %v\n", err)
			return 1
		}
		notes, err := d.Carrier.Clear(ctx, stacks, plane, account)
		d.printNotes(notes)
		if err != nil {
			fmt.Fprintf(d.Stderr, "error: %v\n", err)
			return 1
		}
		return 0
	}

	account, serial, needsToken, err := d.Carrier.Check(ctx, stacks, plane)
	if err != nil {
		fmt.Fprintf(d.Stderr, "error: %v\n", err)
		return 1
	}
	token, code := d.tokenFor(needsToken)
	if code != 0 {
		return code
	}
	notes, err := d.Carrier.Refresh(ctx, stacks, plane, account, serial, token)
	d.printNotes(notes)
	if err != nil {
		fmt.Fprintf(d.Stderr, "error: %v\n", err)
		return 1
	}
	return 0
}

func (d *Deps) runDropSeeder(ctx context.Context, args []string) int {
	strs, bools, positional, err := splitFlags(args, []string{"plane"}, []string{"yes"})
	if err != nil {
		return d.usageError(err)
	}
	plane := planeOf(strs)
	components, stacks, err := d.resolve(positional)
	if err != nil {
		return d.usageError(err)
	}
	components, stacks = filterPlane(components, stacks, plane)
	if len(components) == 0 {
		return d.usageError(fmt.Errorf("no selected components apply to plane %q", plane))
	}
	if err := d.validatePlane(plane); err != nil {
		return d.usageError(err)
	}
	if !bools["yes"] {
		return d.usageError(fmt.Errorf("drop-seeder on plane %q requires --yes confirmation", plane))
	}
	if d.Approval != nil {
		d.Approval.ConfirmFor("drop-seeder", plane, stacks)
	}
	if d.State == nil {
		fmt.Fprintf(d.Stderr, "error: state operations are not wired\n")
		return 1
	}
	account, code := d.authenticate(ctx, stacks, plane, "")
	if code != 0 {
		return code
	}
	return d.forEachStack(stacks, func(stack manifest.Stack) ([]string, error) {
		return d.State.DropSeederState(ctx, plane, account, stack.Name)
	})
}

func planeOf(strs map[string]string) string {
	if plane := strs["plane"]; plane != "" {
		return plane
	}
	return "floci"
}

func splitFlags(args []string, stringFlags, boolFlags []string) (map[string]string, map[string]bool, []string, error) {
	strs := map[string]string{}
	bools := map[string]bool{}
	var positional []string
	terminated := false
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if terminated {
			positional = append(positional, arg)
			continue
		}
		if arg == "--" {
			terminated = true
			continue
		}
		if !strings.HasPrefix(arg, "-") || arg == "-" {
			positional = append(positional, arg)
			continue
		}
		if !strings.HasPrefix(arg, "--") {
			return nil, nil, nil, fmt.Errorf("unknown flag %s (use --name)", arg)
		}
		name := arg[2:]
		value := ""
		hasValue := false
		if eq := strings.Index(name, "="); eq >= 0 {
			value = name[eq+1:]
			name = name[:eq]
			hasValue = true
		}
		if slices.Contains(boolFlags, name) {
			if hasValue {
				switch strings.ToLower(value) {
				case "true", "1":
					bools[name] = true
				case "false", "0":
					bools[name] = false
				default:
					return nil, nil, nil, fmt.Errorf("flag --%s expects a boolean, got %q", name, value)
				}
			} else {
				bools[name] = true
			}
			continue
		}
		if slices.Contains(stringFlags, name) {
			if !hasValue {
				if i+1 >= len(args) {
					return nil, nil, nil, fmt.Errorf("flag --%s requires a value", name)
				}
				next := args[i+1]
				if strings.HasPrefix(next, "-") && next != "-" {
					return nil, nil, nil, fmt.Errorf("flag --%s requires a value", name)
				}
				i++
				value = next
			}
			if value == "" {
				return nil, nil, nil, fmt.Errorf("flag --%s requires a value", name)
			}
			strs[name] = value
			continue
		}
		return nil, nil, nil, fmt.Errorf("unknown flag --%s", name)
	}
	return strs, bools, positional, nil
}

func (d *Deps) authenticate(ctx context.Context, stacks []manifest.Stack, plane, verb string) (string, int) {
	if d.Carrier == nil {
		fmt.Fprintf(d.Stderr, "error: carrier is not wired\n")
		return "", 1
	}
	account, serial, needsToken, err := d.Carrier.Check(ctx, stacks, plane)
	if err != nil {
		fmt.Fprintf(d.Stderr, "error: %v\n", err)
		return "", 1
	}
	token, code := d.tokenFor(needsToken)
	if code != 0 {
		return "", code
	}
	prepare := d.Carrier.Prepare
	if plane == "floci" && verb == "plan" {
		prepare = d.Carrier.PrepareSessionOnly
	}
	if verb == "destroy" {
		// A destroy never needs a converged seeder: session-only
		// assumes existing roles without recreating dropped ones
		// just for cleanup to delete them again.
		prepare = d.Carrier.PrepareSessionOnly
	}
	if err := prepare(ctx, stacks, plane, account, serial, token); err != nil {
		fmt.Fprintf(d.Stderr, "error: %v\n", err)
		return "", 1
	}
	return account, 0
}

func (d *Deps) tokenFor(needsToken bool) (string, int) {
	if !needsToken {
		return "", 0
	}
	if token := strings.TrimSpace(d.Env("ORBIT_MFA_TOKEN")); token != "" {
		if len(token) != 6 || !allDigits(token) {
			fmt.Fprintf(d.Stderr, "error: ORBIT_MFA_TOKEN must be 6 digits\n")
			return "", 2
		}
		return token, 0
	}
	fmt.Fprint(d.Stderr, "MFA code: ")
	var token string
	var err error
	if file, ok := d.Stdin.(*os.File); ok && term.IsTerminal(int(file.Fd())) {
		var raw []byte
		raw, err = term.ReadPassword(int(file.Fd()))
		fmt.Fprintln(d.Stderr)
		token = string(raw)
	} else {
		var line string
		line, err = bufio.NewReader(d.Stdin).ReadString('\n')
		token = line
	}
	token = strings.TrimSpace(token)
	if err != nil && !errors.Is(err, io.EOF) {
		fmt.Fprintf(d.Stderr, "error: reading MFA token: %v\n", err)
		return "", 2
	}
	if token == "" {
		fmt.Fprintf(d.Stderr, "error: MFA token required: set ORBIT_MFA_TOKEN or provide one on stdin\n")
		return "", 2
	}
	if len(token) != 6 || !allDigits(token) {
		fmt.Fprintf(d.Stderr, "error: MFA token must be 6 digits\n")
		return "", 2
	}
	return token, 0
}

func allDigits(s string) bool {
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return len(s) > 0
}

func (d *Deps) preflight(ctx context.Context, stacks []manifest.Stack, plane, account string) int {
	if d.Preflight == nil {
		fmt.Fprintf(d.Stderr, "error: preflight is not wired\n")
		return 1
	}
	notes, err := d.Preflight.Check(ctx, stacks, plane, account)
	d.printNotes(notes)
	if err != nil {
		fmt.Fprintf(d.Stderr, "error: %v\n", err)
		return 1
	}
	return 0
}

func (d *Deps) forEachStack(stacks []manifest.Stack, op func(manifest.Stack) ([]string, error)) int {
	failed := false
	for _, stack := range stacks {
		notes, err := op(stack)
		d.printNotes(notes)
		if err != nil {
			fmt.Fprintf(d.Stderr, "error: %s: %v\n", stack.Name, err)
			failed = true
		}
	}
	if failed {
		return 1
	}
	return 0
}

func (d *Deps) report(results []engine.Result, runErr error) int {
	failed := runErr != nil
	if len(results) == 0 && runErr == nil {
		fmt.Fprintf(d.Stderr, "error: no components ran\n")
		failed = true
	}
	for _, result := range results {
		text := result.Status
		if result.Detail != "" {
			text = result.Detail
		}
		fmt.Fprintf(d.Stdout, "%s %s\n", result.Component, text)
		d.printNotes(result.Notes)
		if result.Err != nil {
			fmt.Fprintf(d.Stderr, "error: %s: %v\n", result.Component, result.Err)
			failed = true
		} else if result.Status == "failed" || result.Driver.ExitCode != 0 {
			failed = true
		}
	}
	if runErr != nil {
		fmt.Fprintf(d.Stderr, "error: %v\n", runErr)
	}
	if failed {
		return 1
	}
	return 0
}

func (d *Deps) printNotes(notes []string) {
	for _, note := range notes {
		fmt.Fprintln(d.Stdout, note)
	}
}

func (d *Deps) usageError(err error) int {
	fmt.Fprintf(d.Stderr, "error: %v\n\n%s", err, usage)
	return 2
}

func (d *Deps) validatePlane(plane string) error {
	if _, ok := d.Manifest.Planes[plane]; !ok {
		return fmt.Errorf("unknown plane %q (known: %s)", plane, strings.Join(sortedPlaneNames(d.Manifest), ", "))
	}
	return nil
}

func sortedPlaneNames(m *manifest.Manifest) []string {
	names := make([]string, 0, len(m.Planes))
	for name := range m.Planes {
		names = append(names, name)
	}
	slices.Sort(names)
	return names
}

func filterPlane(components []manifest.Component, stacks []manifest.Stack, plane string) ([]manifest.Component, []manifest.Stack) {
	kept := make([]manifest.Component, 0, len(components))
	used := map[string]bool{}
	for _, component := range components {
		if len(component.Planes) == 0 || slices.Contains(component.Planes, plane) {
			kept = append(kept, component)
			used[component.Stack] = true
		}
	}
	var keptStacks []manifest.Stack
	for _, stack := range stacks {
		if used[stack.Name] {
			keptStacks = append(keptStacks, stack)
		}
	}
	return kept, keptStacks
}

func (d *Deps) resolve(names []string) ([]manifest.Component, []manifest.Stack, error) {
	if len(names) == 0 {
		return nil, nil, fmt.Errorf("at least one component or stack target is required")
	}
	componentSet := map[string]bool{}
	for _, name := range names {
		found := false
		for _, component := range d.Manifest.Components {
			if component.ID == name {
				componentSet[component.ID] = true
				found = true
			}
		}
		for _, stack := range d.Manifest.Stacks {
			if stack.Name == name || stack.Slug == name {
				found = true
				for _, component := range d.Manifest.Components {
					if component.Stack == stack.Name {
						componentSet[component.ID] = true
					}
				}
			}
		}
		if !found {
			return nil, nil, fmt.Errorf("unknown target %q", name)
		}
	}

	var components []manifest.Component
	usedStacks := map[string]bool{}
	for _, component := range d.Manifest.Components {
		if componentSet[component.ID] {
			components = append(components, component)
			usedStacks[component.Stack] = true
		}
	}
	var stacks []manifest.Stack
	for _, stack := range d.Manifest.Stacks {
		if usedStacks[stack.Name] {
			stacks = append(stacks, stack)
		}
	}
	return components, stacks, nil
}
