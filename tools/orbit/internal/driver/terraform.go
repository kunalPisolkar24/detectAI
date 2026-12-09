package driver

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/manifest"
)

type TerraformDriver struct {
	Runner Runner

	initMu sync.Mutex
}

func NewTerraform(runner Runner) *TerraformDriver {
	return &TerraformDriver{Runner: runner}
}

func (d *TerraformDriver) Plan(ctx context.Context, stack manifest.Stack, opts Options) (Result, error) {
	return d.run(ctx, stack, opts, "plan", []string{"-input=false"})
}

func (d *TerraformDriver) Apply(ctx context.Context, stack manifest.Stack, opts Options) (Result, error) {
	return d.run(ctx, stack, opts, "apply", []string{"-input=false", "-auto-approve"})
}

func (d *TerraformDriver) Destroy(ctx context.Context, stack manifest.Stack, opts Options) (Result, error) {
	return d.run(ctx, stack, opts, "destroy", []string{"-input=false", "-auto-approve"})
}

func (d *TerraformDriver) run(
	ctx context.Context,
	stack manifest.Stack,
	opts Options,
	verb string,
	verbArgs []string,
) (Result, error) {
	env := opts.Env
	if stack.TerraformRoot != "" {
		dataDir, err := os.MkdirTemp("", "orbit-tfdata-*")
		if err != nil {
			return Result{}, fmt.Errorf("create terraform data dir: %w", err)
		}
		defer os.RemoveAll(dataDir)
		env = cloneEnv(opts.Env)
		env["TF_DATA_DIR"] = dataDir
		if _, ok := env["TF_PLUGIN_CACHE_DIR"]; !ok {
			if cacheDir, err := pluginCacheDir(); err == nil {
				env["TF_PLUGIN_CACHE_DIR"] = cacheDir
			}
		}
	}

	args := []string{"init", "-reconfigure"}
	args = append(args, backendFlags(opts.Backend)...)
	if stack.TerraformRoot != "" {
		args = append([]string{fmt.Sprintf("-chdir=%s", stack.TerraformRoot)}, args...)
	}

	d.initMu.Lock()
	init, err := d.Runner.Run(ctx, "terraform", args, env)
	d.initMu.Unlock()
	if err != nil {
		return Result{}, err
	}
	if init.ExitCode != 0 {
		return init, nil
	}

	verbCall := append([]string{verb}, verbArgs...)
	for _, target := range opts.Targets {
		verbCall = append(verbCall, "-target="+target)
	}
	if stack.TerraformRoot != "" {
		verbCall = append([]string{fmt.Sprintf("-chdir=%s", stack.TerraformRoot)}, verbCall...)
	}
	return d.Runner.Run(ctx, "terraform", verbCall, env)
}

func cloneEnv(env map[string]string) map[string]string {
	out := make(map[string]string, len(env)+2)
	for key, value := range env {
		out[key] = value
	}
	return out
}

func pluginCacheDir() (string, error) {
	root, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(root, "orbit", "terraform-plugin-cache")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	return dir, nil
}

func backendFlags(backend Backend) []string {
	flags := []string{
		"-backend-config=bucket=" + backend.Bucket,
		"-backend-config=key=" + backend.Key,
		"-backend-config=region=" + backend.Region,
	}
	if backend.Endpoint == "" {
		return append(flags, "-backend-config=encrypt=true", "-backend-config=use_lockfile=true")
	}
	return append(flags,
		"-backend-config=encrypt=false",
		"-backend-config=skip_credentials_validation=true",
		"-backend-config=skip_metadata_api_check=true",
		"-backend-config=skip_requesting_account_id=true",
		"-backend-config=skip_region_validation=true",
		"-backend-config=use_path_style=true",
		fmt.Sprintf("-backend-config=endpoints={s3=%q}", backend.Endpoint),
	)
}
