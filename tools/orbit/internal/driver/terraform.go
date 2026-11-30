package driver

import (
	"context"
	"fmt"

	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/manifest"
)

type TerraformDriver struct {
	Runner Runner
}

func NewTerraform(runner Runner) *TerraformDriver {
	return &TerraformDriver{Runner: runner}
}

func (d *TerraformDriver) Plan(ctx context.Context, stack manifest.Stack, backend Backend, env map[string]string) (Result, error) {
	return d.run(ctx, stack, backend, env, "plan", []string{"-input=false"})
}

func (d *TerraformDriver) Apply(ctx context.Context, stack manifest.Stack, backend Backend, env map[string]string) (Result, error) {
	return d.run(ctx, stack, backend, env, "apply", []string{"-input=false"})
}

func (d *TerraformDriver) Destroy(ctx context.Context, stack manifest.Stack, backend Backend, env map[string]string) (Result, error) {
	return d.run(ctx, stack, backend, env, "destroy", []string{"-input=false", "-auto-approve"})
}

func (d *TerraformDriver) run(
	ctx context.Context,
	stack manifest.Stack,
	backend Backend,
	env map[string]string,
	verb string,
	verbArgs []string,
) (Result, error) {
	args := []string{"init", "-reconfigure"}
	args = append(args, backendFlags(backend)...)
	if stack.TerraformRoot != "" {
		args = append([]string{fmt.Sprintf("-chdir=%s", stack.TerraformRoot)}, args...)
	}

	init, err := d.Runner.Run(ctx, "terraform", args, env)
	if err != nil {
		return Result{}, err
	}
	if init.ExitCode != 0 {
		return init, nil
	}

	verbCall := append([]string{verb}, verbArgs...)
	if stack.TerraformRoot != "" {
		verbCall = append([]string{fmt.Sprintf("-chdir=%s", stack.TerraformRoot)}, verbCall...)
	}
	return d.Runner.Run(ctx, "terraform", verbCall, env)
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
