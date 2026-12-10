package engine_test

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/driver"
	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/manifest"
	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/values"
)

type applyErrDriver struct{ err error }

func (d applyErrDriver) Plan(_ context.Context, _ manifest.Stack, opts driver.Options) (driver.Result, error) {
	if opts.PlanOut != "" {
		_ = os.WriteFile(opts.PlanOut, []byte("fake saved plan"), 0o600)
	}
	return driver.Result{}, nil
}

func (d applyErrDriver) Apply(_ context.Context, _ manifest.Stack, _ driver.Options) (driver.Result, error) {
	return driver.Result{}, d.err
}

func (d applyErrDriver) Destroy(_ context.Context, _ manifest.Stack, _ driver.Options) (driver.Result, error) {
	return driver.Result{}, nil
}

func TestApplyDriverErrorPropagatesToResult(t *testing.T) {
	m := loadManifest(t, catalog)
	want := errors.New("apply boom")
	r := runner(m, values.SourceFunc(emptySource), applyErrDriver{err: want})
	results, err := r.Run(context.Background(), selectComponents(t, m, "queue"), "floci", "apply", "000000000000")
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 1 || results[0].Status != "failed" || !errors.Is(results[0].Err, want) {
		t.Fatalf("results = %+v, want failed with apply boom (err must not be shadowed)", results)
	}
	if results[0].Err != nil && !strings.Contains(results[0].Err.Error(), "apply boom") {
		t.Errorf("err = %v", results[0].Err)
	}
}
