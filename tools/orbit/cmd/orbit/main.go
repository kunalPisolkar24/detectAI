package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	tea "charm.land/bubbletea/v2"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/iam"
	"github.com/aws/aws-sdk-go-v2/service/sts"

	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/carrier"
	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/driver"
	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/engine"
	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/manifest"
	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/outputs"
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
	ctx := context.Background()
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
	cache := carrier.Cache{Dir: filepath.Join(m.Dir, "tools", "orbit", ".session-cache")}
	assumer := &carrier.Assumer{
		Identity: stsClient,
		STS:      stsClient,
		IAM:      iam.NewFromConfig(awsConfig),
		Manifest: m,
		Cache:    cache,
	}

	provider := outputs.Chain{
		outputs.Static{Manifest: m},
		&outputs.Terraform{Manifest: m, Runner: driver.ExecRunner{}},
	}
	runner := &engine.Runner{
		Manifest: m,
		Resolver: &values.Resolver{Sources: []values.ValueSource{
			values.EnvFileSource{},
			values.BindingSource{Manifest: m, Provider: provider},
		}},
		Driver:      driver.NewTerraform(driver.ExecRunner{}),
		Compose:     driver.ComposeDriver{Dir: m.Dir, Runner: driver.ExecRunner{}},
		Credentials: assumer,
	}
	if _, err := tea.NewProgram(tui.New(m, runner, assumer)).Run(); err != nil {
		fail(err)
	}
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "error:", err)
	os.Exit(1)
}
