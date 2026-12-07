package engine

import (
	"context"
	"fmt"

	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/driver"
	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/manifest"
)

type SnapshotInfo struct {
	Path    string
	Serial  int
	SavedAt string
	Latest  bool
}

type StackState struct {
	Stack         string
	Slug          string
	Bucket        string
	Key           string
	LedgerPresent bool
	Snapshots     []SnapshotInfo
}

func (r *Runner) StateStatus(ctx context.Context, plane, account string, stacks []manifest.Stack) ([]StackState, error) {
	views := make([]StackState, 0, len(stacks))
	for _, stack := range stacks {
		backend, env, err, _ := r.prepareStack(ctx, stack, plane, account)
		if err != nil {
			return nil, err
		}
		if err := r.probe(ctx, backend); err != nil {
			return nil, err
		}
		status, err := r.Store.Status(ctx, plane, stack.Slug, backend, env)
		if err != nil {
			return nil, err
		}
		view := StackState{
			Stack:         stack.Name,
			Slug:          stack.Slug,
			Bucket:        status.Bucket,
			Key:           status.Key,
			LedgerPresent: status.LedgerPresent,
		}
		for _, snapshot := range status.Snapshots {
			view.Snapshots = append(view.Snapshots, SnapshotInfo{
				Path:    snapshot.Path,
				Serial:  snapshot.Serial,
				SavedAt: snapshot.SavedAt,
				Latest:  snapshot.Latest,
			})
		}
		views = append(views, view)
	}
	return views, nil
}

func (r *Runner) BackupState(ctx context.Context, plane, account, stackName string) ([]string, error) {
	stack, backend, env, err := r.prepareNamedStack(ctx, plane, account, stackName)
	if err != nil {
		return nil, err
	}
	return r.Store.Backup(ctx, plane, stack.Slug, backend, env)
}

func (r *Runner) RestoreState(ctx context.Context, plane, account, stackName string, force bool) ([]string, error) {
	stack, backend, env, err := r.prepareNamedStack(ctx, plane, account, stackName)
	if err != nil {
		return nil, err
	}
	if err := r.Ensurer.Ensure(ctx, plane, backend, env); err != nil {
		return nil, err
	}
	return r.Store.RestoreFrom(ctx, plane, stack.Slug, backend, env, "", force)
}

func (r *Runner) prepareNamedStack(ctx context.Context, plane, account, stackName string) (manifest.Stack, driver.Backend, map[string]string, error) {
	stack, ok := r.stackNamed(stackName)
	if !ok {
		return manifest.Stack{}, driver.Backend{}, nil, fmt.Errorf("unknown stack %q", stackName)
	}
	backend, env, err, _ := r.prepareStack(ctx, stack, plane, account)
	if err != nil {
		return manifest.Stack{}, driver.Backend{}, nil, err
	}
	if err := r.probe(ctx, backend); err != nil {
		return manifest.Stack{}, driver.Backend{}, nil, err
	}
	return stack, backend, env, nil
}

func (r *Runner) probe(ctx context.Context, backend driver.Backend) error {
	if r.Prober == nil || backend.Endpoint == "" {
		return nil
	}
	return r.Prober(ctx, backend.Endpoint)
}
