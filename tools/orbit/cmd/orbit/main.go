package main

import (
	"fmt"
	"os"
	"path/filepath"

	tea "charm.land/bubbletea/v2"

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
	path, err := findManifest()
	if err != nil {
		fail(err)
	}
	m, err := manifest.Load(path)
	if err != nil {
		fail(err)
	}

	provider := outputs.Chain{
		outputs.Static{Manifest: m},
		&outputs.Terraform{Manifest: m, Runner: driver.ExecRunner{}},
	}
	runner := &engine.Runner{
		Manifest: m,
		Resolver: &values.Resolver{Sources: []values.ValueSource{
			values.EnvFileSource{},
			values.BindingSource{Provider: provider},
		}},
		Driver: driver.NewTerraform(driver.ExecRunner{}),
	}
	if _, err := tea.NewProgram(tui.New(m, runner)).Run(); err != nil {
		fail(err)
	}
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "error:", err)
	os.Exit(1)
}
