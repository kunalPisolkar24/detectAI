package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	tea "charm.land/bubbletea/v2"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/iam"
	"github.com/aws/aws-sdk-go-v2/service/sts"

	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/audit"
	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/carrier"
	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/cli"
	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/driver"
	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/engine"
	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/guard"
	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/manifest"
	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/newrelic"
	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/outputs"
	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/preflight"
	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/recovery"
	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/secretsverify"
	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/state"
	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/tui"
	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/values"
)

func findManifest() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		candidate := filepath.Join(dir, "orbit.yaml")
		if _, err := os.Stat(candidate); err == nil {
			return candidate, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", fmt.Errorf("orbit.yaml not found above the current directory")
		}
		dir = parent
	}
}

func main() {
	if len(os.Args) > 1 && (os.Args[1] == "--help" || os.Args[1] == "-h" || os.Args[1] == "help") {
		cli.PrintUsage(os.Stdout)
		return
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	path, err := findManifest()
	if err != nil {
		fail(err)
	}
	m, err := manifest.Load(path)
	if err != nil {
		fail(err)
	}

	awsConfig, err := config.LoadDefaultConfig(ctx)
	if err != nil {
		fail(fmt.Errorf("load AWS config: %w", err))
	}
	stsClient := sts.NewFromConfig(awsConfig)
	projectRoot, err := state.ProjectRoot(m.Project)
	if err != nil {
		fail(err)
	}
	cache := carrier.Cache{Dir: filepath.Join(projectRoot, "sessions")}
	assumer := &carrier.Assumer{
		Identity: stsClient,
		STS:      stsClient,
		IAM:      iam.NewFromConfig(awsConfig),
		Manifest: m,
		Cache:    cache,
	}

	provider := &outputs.StateProvider{Manifest: m}
	store, err := state.NewLedgerStore(m.Project)
	if err != nil {
		fail(err)
	}
	nrClient := newrelic.New()
	approval := engine.NewApproval()
	verifier := secretsverify.New()
	verifier.Resources = m.ResourcesForStack
	verifier.ValuesTypes = map[string]bool{}
	for resourceType, schema := range m.Schema.Resources {
		if schema.TFVarShape == "values" {
			verifier.ValuesTypes[resourceType] = true
		}
	}
	approval.Planes = m.Planes
	events := make(chan engine.Event, 128)
	runner := &engine.Runner{
		Manifest: m,
		Resolver: &values.Resolver{Sources: []values.ValueSource{
			values.EnvFileSource{},
			values.BindingSource{Manifest: m, Provider: provider},
		}},
		Driver:      driver.NewTerraform(driver.ExecRunner{}),
		Compose:     driver.ComposeDriver{Dir: m.Dir, Runner: driver.ExecRunner{}},
		Credentials: assumer,
		Ensurer:     state.NewS3(),
		Store:       store,
		Prober:      state.Probe,
		Approver:    approval,
		Guard:       &guard.PlanGuard{Boards: nrClient},
		Recoverer:   recovery.New(nrClient),
		Auditor:     audit.New(nrClient),
		Verifier:    verifier,
		Forcer:      verifier,
		Outputs:     provider,
		Progress:    engine.ChannelProgress{Ch: events},
	}
	app := tui.New(m, runner, assumer)
	app.SetContext(ctx)
	app.SetProgress(events)
	checker := &preflight.Checker{Client: nrClient, Root: m.Dir, Sources: runner.Resolver}
	app.SetPreflight(checker)
	app.SetApproval(approval)
	app.SetState(runner)
	if len(os.Args) > 1 {
		runner.Progress = nil
		os.Exit(cli.Run(ctx, os.Args[1:], cli.Deps{
			Manifest:  m,
			Runner:    runner,
			Carrier:   assumer,
			Preflight: checker,
			State:     runner,
			Approval:  approval,
			Stdout:    os.Stdout,
			Stderr:    os.Stderr,
			Stdin:     os.Stdin,
			Env:       os.Getenv,
		}))
	}
	if _, err := tea.NewProgram(app).Run(); err != nil {
		fail(err)
	}
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "error:", err)
	os.Exit(1)
}
