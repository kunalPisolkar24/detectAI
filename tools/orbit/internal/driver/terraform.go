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

	initOnce sync.Once
	initSem  chan struct{}
}

func NewTerraform(runner Runner) *TerraformDriver {
	return &TerraformDriver{Runner: runner, initSem: make(chan struct{}, 1)}
}

func (d *TerraformDriver) acquireInit(ctx context.Context) (func(), error) {
	d.initOnce.Do(func() {
		if d.initSem == nil {
			d.initSem = make(chan struct{}, 1)
		}
	})
	select {
	case d.initSem <- struct{}{}:
		return func() { <-d.initSem }, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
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
			cacheDir, err := pluginCacheDir()
			if err != nil {
				return Result{}, fmt.Errorf("terraform plugin cache dir: %w", err)
			}
			env["TF_PLUGIN_CACHE_DIR"] = cacheDir
		}
	}

	args := []string{"init", "-reconfigure"}
	args = append(args, backendFlags(opts.Backend)...)
	if stack.TerraformRoot != "" {
		args = append([]string{fmt.Sprintf("-chdir=%s", stack.TerraformRoot)}, args...)
	}

	release, err := d.acquireInit(ctx)
	if err != nil {
		return Result{}, err
	}
	init, err := d.Runner.Run(ctx, "terraform", args, env)
	release()
	if err != nil {
		return Result{}, err
	}
	if init.ExitCode != 0 {
		return init, nil
	}

	if verb == "plan" && opts.PlanOut != "" {
		verbArgs = append(verbArgs, "-out="+opts.PlanOut)
	}
	if verb == "apply" && opts.PlanOut != "" {
		if _, err := os.Stat(opts.PlanOut); err == nil {
			verbCall := []string{verb, "-input=false", opts.PlanOut}
			if stack.TerraformRoot != "" {
				verbCall = append([]string{fmt.Sprintf("-chdir=%s", stack.TerraformRoot)}, verbCall...)
			}
			return d.Runner.Run(ctx, "terraform", verbCall, env)
		}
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
