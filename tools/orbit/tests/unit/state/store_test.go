package state_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	s3types "github.com/aws/aws-sdk-go-v2/service/s3/types"
	"github.com/aws/smithy-go"

	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/driver"
	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/state"
)

const validState = `{"version":4,"serial":7,"resources":[]}`

func missingLedger() error {
	return &smithy.OperationError{
		ServiceID:     "S3",
		OperationName: "HeadObject",
		Err:           &smithy.GenericAPIError{Code: "NoSuchKey", Message: "not found"},
	}
}

func storeWith(client state.Client, dir string) *state.LedgerStore {
	return &state.LedgerStore{
		NewClient: func(string, driver.Backend, map[string]string) (state.Client, error) {
			return client, nil
		},
		Dir: dir,
		Now: func() time.Time { return time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC) },
	}
}

func writeSnapshot(t *testing.T, dir, slug, plane, content, meta string) string {
	t.Helper()
	folder := filepath.Join(dir, slug, plane)
	if err := os.MkdirAll(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(folder, "latest.tfstate")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	if meta != "" {
		if err := os.WriteFile(strings.TrimSuffix(path, ".tfstate")+".meta.json", []byte(meta), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return path
}

func TestRestoreNoopWhenLedgerExists(t *testing.T) {
	client := &fakeS3{}
	notes, err := storeWith(client, t.TempDir()).Restore(context.Background(), "floci", "observability", testBackend(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(notes) != 0 || client.putKey != "" {
		t.Fatalf("notes = %v, put key = %q", notes, client.putKey)
	}
}

func TestRestoreFromSnapshot(t *testing.T) {
	dir := t.TempDir()
	writeSnapshot(t, dir, "observability", "floci", validState, `{"slug":"observability","plane":"floci","serial":7}`)
	client := &fakeS3{objectHeadErr: missingLedger()}

	notes, err := storeWith(client, dir).Restore(context.Background(), "floci", "observability", testBackend(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(notes) != 1 || !strings.Contains(notes[0], "restoring") {
		t.Fatalf("notes = %v", notes)
	}
	if client.putKey != testBackend().Key || string(client.putBody) != validState {
		t.Fatalf("put key = %q, body = %q", client.putKey, client.putBody)
	}
}

func TestRestoreWithoutSnapshotStartsFresh(t *testing.T) {
	client := &fakeS3{objectHeadErr: missingLedger()}
	notes, err := storeWith(client, t.TempDir()).Restore(context.Background(), "floci", "observability", testBackend(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(notes) != 0 {
		t.Fatalf("notes = %v, want none for a fresh start", notes)
	}
	if client.putKey != "" {
		t.Errorf("nothing should be written without a snapshot: %q", client.putKey)
	}
}

func TestProjectRootHonorsXDGDataHome(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", "/xdgdata")
	root, err := state.ProjectRoot("detectai")
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join("/xdgdata", "orbit", "detectai"); root != want {
		t.Errorf("root = %q, want %q", root, want)
	}
}

func TestNewLedgerStoreScopesDirAndMigratesLegacy(t *testing.T) {
	xdg := t.TempDir()
	t.Setenv("XDG_DATA_HOME", xdg)
	legacyFile := filepath.Join(xdg, "orbit", "state", "infra", "floci", "latest.tfstate")
	if err := os.MkdirAll(filepath.Dir(legacyFile), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(legacyFile, []byte(validState), 0o600); err != nil {
		t.Fatal(err)
	}

	store, err := state.NewLedgerStore("detectai")
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(xdg, "orbit", "detectai", "state"); store.Dir != want {
		t.Errorf("store dir = %q, want %q", store.Dir, want)
	}
	if _, err := os.Stat(filepath.Join(store.Dir, "infra", "floci", "latest.tfstate")); err != nil {
		t.Errorf("legacy snapshot should migrate into the project dir: %v", err)
	}
	if _, err := os.Stat(legacyFile); !os.IsNotExist(err) {
		t.Errorf("legacy snapshot should be gone after migration, stat err = %v", err)
	}
}

func TestNewLedgerStoreLeavesLegacyWhenTargetExists(t *testing.T) {
	xdg := t.TempDir()
	t.Setenv("XDG_DATA_HOME", xdg)
	legacyFile := filepath.Join(xdg, "orbit", "state", "infra", "floci", "latest.tfstate")
	if err := os.MkdirAll(filepath.Dir(legacyFile), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(legacyFile, []byte(validState), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(xdg, "orbit", "detectai", "state"), 0o700); err != nil {
		t.Fatal(err)
	}

	if _, err := state.NewLedgerStore("detectai"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(legacyFile); err != nil {
		t.Errorf("legacy snapshot should be left alone when the project dir exists: %v", err)
	}
}

func TestNewLedgerStoreRejectsInvalidProject(t *testing.T) {
	for _, project := range []string{"", "../evil", "a/b"} {
		if _, err := state.NewLedgerStore(project); err == nil {
			t.Errorf("project %q should be rejected", project)
		}
	}
}

func TestRestoreFromRejectsOtherProjectSnapshot(t *testing.T) {
	dir := t.TempDir()
	path := writeSnapshot(t, dir, "observability", "floci", validState, `{"project":"otherproj","slug":"observability","plane":"floci","serial":7}`)
	client := &fakeS3{objectHeadErr: missingLedger()}
	store := storeWith(client, dir)
	store.Project = "detectai"
	_, err := store.RestoreFrom(context.Background(), "floci", "observability", testBackend(), nil, path, true)
	if err == nil || !strings.Contains(err.Error(), "belongs to project") {
		t.Fatalf("err = %v, want project provenance refusal", err)
	}
	if client.putKey != "" {
		t.Errorf("nothing should be written: %q", client.putKey)
	}
}

func TestRestoreFromAcceptsLegacyMetaWithoutProject(t *testing.T) {
	dir := t.TempDir()
	path := writeSnapshot(t, dir, "observability", "floci", validState, `{"slug":"observability","plane":"floci","serial":7}`)
	client := &fakeS3{objectHeadErr: missingLedger()}
	store := storeWith(client, dir)
	store.Project = "detectai"
	notes, err := store.RestoreFrom(context.Background(), "floci", "observability", testBackend(), nil, path, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(notes) != 1 || client.putKey != testBackend().Key {
		t.Fatalf("notes = %v, put key = %q", notes, client.putKey)
	}
}

func TestRemoveLocalSnapshots(t *testing.T) {
	dir := t.TempDir()
	writeSnapshot(t, dir, "observability", "floci", validState, `{"slug":"observability","plane":"floci","serial":7}`)
	folder := filepath.Join(dir, "observability", "floci")
	if err := os.WriteFile(filepath.Join(folder, "extra.tfstate"), []byte(validState), 0o600); err != nil {
		t.Fatal(err)
	}

	removed, err := storeWith(&fakeS3{}, dir).RemoveLocalSnapshots("floci", "observability")
	if err != nil {
		t.Fatal(err)
	}
	if removed != 2 {
		t.Errorf("removed = %d, want 2", removed)
	}
	if _, err := os.Stat(folder); !os.IsNotExist(err) {
		t.Errorf("snapshot dir should be gone, stat err = %v", err)
	}
}

func TestRestoreRejectsForeignSnapshot(t *testing.T) {
	dir := t.TempDir()
	writeSnapshot(t, dir, "observability", "floci", validState, `{"slug":"chats","plane":"floci"}`)
	client := &fakeS3{objectHeadErr: missingLedger()}

	_, err := storeWith(client, dir).Restore(context.Background(), "floci", "observability", testBackend(), nil)
	if err == nil || !strings.Contains(err.Error(), "belongs to stack") {
		t.Fatalf("err = %v", err)
	}
	if client.putKey != "" {
		t.Errorf("foreign snapshot must not be written: %q", client.putKey)
	}
}

func TestRestoreRejectsInvalidState(t *testing.T) {
	dir := t.TempDir()
	writeSnapshot(t, dir, "observability", "floci", `{"version":4}`, "")
	client := &fakeS3{objectHeadErr: missingLedger()}

	_, err := storeWith(client, dir).Restore(context.Background(), "floci", "observability", testBackend(), nil)
	if err == nil || !strings.Contains(err.Error(), "not a Terraform state file") {
		t.Fatalf("err = %v", err)
	}
}

func TestSnapshotWritesLatestAndTimestamp(t *testing.T) {
	dir := t.TempDir()
	client := &fakeS3{objectBody: []byte(validState)}

	notes, err := storeWith(client, dir).Snapshot(context.Background(), "floci", "observability", testBackend(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(notes) != 1 || !strings.Contains(notes[0], "saved local state snapshot") {
		t.Fatalf("notes = %v", notes)
	}
	latest := filepath.Join(dir, "observability", "floci", "latest.tfstate")
	content, err := os.ReadFile(latest)
	if err != nil {
		t.Fatal(err)
	}
	if string(content) != validState {
		t.Errorf("latest = %q", content)
	}
	metaContent, err := os.ReadFile(strings.TrimSuffix(latest, ".tfstate") + ".meta.json")
	if err != nil {
		t.Fatal(err)
	}
	var meta map[string]any
	if err := json.Unmarshal(metaContent, &meta); err != nil {
		t.Fatal(err)
	}
	if meta["slug"] != "observability" || meta["plane"] != "floci" || meta["serial"] != float64(7) {
		t.Errorf("meta = %v", meta)
	}
	timestamped, err := filepath.Glob(filepath.Join(dir, "observability", "floci", "20261206-120000*.tfstate"))
	if err != nil || len(timestamped) != 1 {
		t.Errorf("timestamped snapshot missing: matches = %v, err = %v", timestamped, err)
	}
}

func TestSnapshotWithoutLedgerReportsNothingToSave(t *testing.T) {
	client := &fakeS3{objectHeadErr: missingLedger()}
	notes, err := storeWith(client, t.TempDir()).Snapshot(context.Background(), "floci", "observability", testBackend(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(notes) != 1 || !strings.Contains(notes[0], "nothing to save") {
		t.Fatalf("notes = %v", notes)
	}
}

func TestStatusReportsLedgerAndSnapshots(t *testing.T) {
	dir := t.TempDir()
	writeSnapshot(t, dir, "observability", "floci", validState, `{"slug":"observability","plane":"floci","serial":7,"saved_at":"2026-12-06T12:00:00Z"}`)

	status, err := storeWith(&fakeS3{}, dir).Status(context.Background(), "floci", "observability", testBackend(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if !status.LedgerPresent || status.Bucket != testBackend().Bucket || status.Key != testBackend().Key {
		t.Fatalf("status = %+v", status)
	}
	if len(status.Snapshots) != 1 || !status.Snapshots[0].Latest || status.Snapshots[0].Serial != 7 {
		t.Fatalf("snapshots = %+v", status.Snapshots)
	}

	status, err = storeWith(&fakeS3{objectHeadErr: missingLedger()}, dir).Status(context.Background(), "floci", "observability", testBackend(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if status.LedgerPresent {
		t.Errorf("ledger should report empty after a floci restart: %+v", status)
	}
}

func TestBackupWorksOnAwsPlane(t *testing.T) {
	dir := t.TempDir()
	backend := testBackend()
	backend.Endpoint = ""
	client := &fakeS3{objectBody: []byte(validState)}

	notes, err := storeWith(client, dir).Backup(context.Background(), "aws", "observability", backend, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(notes) != 1 || !strings.Contains(notes[0], "saved local state snapshot") {
		t.Fatalf("notes = %v", notes)
	}
	if _, err := os.Stat(filepath.Join(dir, "observability", "aws", "latest.tfstate")); err != nil {
		t.Errorf("explicit AWS backup should write a snapshot: %v", err)
	}
}

func TestRestoreFromRefusesExistingLedgerWithoutForce(t *testing.T) {
	dir := t.TempDir()
	path := writeSnapshot(t, dir, "observability", "floci", validState, `{"slug":"observability","plane":"floci","serial":7}`)
	client := &fakeS3{}
	store := storeWith(client, dir)

	_, err := store.RestoreFrom(context.Background(), "floci", "observability", testBackend(), nil, path, false)
	if err == nil || !strings.Contains(err.Error(), "is not empty") {
		t.Fatalf("err = %v", err)
	}
	if client.putKey != "" {
		t.Errorf("nothing should be written without force: %q", client.putKey)
	}

	notes, err := store.RestoreFrom(context.Background(), "floci", "observability", testBackend(), nil, path, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(notes) != 1 || client.putKey != testBackend().Key || string(client.putBody) != validState {
		t.Fatalf("notes = %v, put key = %q, body = %q", notes, client.putKey, client.putBody)
	}
}

func TestProbe(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	defer server.Close()
	if err := state.Probe(context.Background(), server.URL); err != nil {
		t.Errorf("any HTTP response means the emulator is up: %v", err)
	}

	dead := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {}))
	deadURL := dead.URL
	dead.Close()
	err := state.Probe(context.Background(), deadURL)
	if !errors.Is(err, state.ErrEmulatorUnreachable) {
		t.Fatalf("err = %v, want emulator unreachable", err)
	}
	if want := "emulator unreachable at " + deadURL + " (docker start floci)"; err.Error() != want {
		t.Errorf("err = %q, want %q", err.Error(), want)
	}
	if errors.Unwrap(err) == nil {
		t.Error("the dial cause should stay in the error chain")
	}
}

func TestPurgeWalksPagesAndDeletesBucket(t *testing.T) {
	client := &fakeS3{pages: []purgePage{
		{
			versions: []s3types.ObjectVersion{
				{Key: aws.String("observability/floci/terraform.tfstate"), VersionId: aws.String("v1")},
				{Key: aws.String("observability/floci/terraform.tfstate"), VersionId: aws.String("v2")},
			},
			markers:   []s3types.DeleteMarkerEntry{{Key: aws.String("old/key"), VersionId: aws.String("m1")}},
			truncated: true,
			nextKey:   "observability/floci/terraform.tfstate",
			nextVid:   "v2",
		},
		{
			versions: []s3types.ObjectVersion{{Key: aws.String("observability/floci/terraform.tfstate"), VersionId: aws.String("v3")}},
		},
	}}

	outcome, err := storeWith(client, t.TempDir()).Purge(context.Background(), "floci", "observability", testBackend(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if !client.bucketDeleted {
		t.Error("bucket should be deleted after purging versions")
	}
	// Scoped purge: only the stack prefix is deleted; old/key is left alone.
	want := []string{
		"observability/floci/terraform.tfstate@v1",
		"observability/floci/terraform.tfstate@v2",
		"observability/floci/terraform.tfstate@v3",
	}
	if strings.Join(client.deleted, ",") != strings.Join(want, ",") {
		t.Errorf("deleted = %v, want %v", client.deleted, want)
	}
	if outcome.Versions != 3 {
		t.Errorf("versions = %d, want 3", outcome.Versions)
	}
	if len(outcome.Notes) != 1 || !strings.Contains(outcome.Notes[0], "(3 object versions)") {
		t.Fatalf("notes = %v", outcome.Notes)
	}
}

func TestPurgeMissingBucketIsAlreadyGone(t *testing.T) {
	client := &fakeS3{listErr: &smithy.OperationError{
		ServiceID:     "S3",
		OperationName: "ListObjectVersions",
		Err:           &smithy.GenericAPIError{Code: "NoSuchBucket", Message: "gone"},
	}}
	outcome, err := storeWith(client, t.TempDir()).Purge(context.Background(), "floci", "observability", testBackend(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if !outcome.AlreadyGone || len(outcome.Notes) != 1 || !strings.Contains(outcome.Notes[0], "already gone") {
		t.Fatalf("outcome = %+v, want already gone", outcome)
	}
	if client.bucketDeleted {
		t.Error("bucket delete should not run when the bucket is already gone")
	}
}

func TestStatusPaginationDoesNotConverge(t *testing.T) {
	client := &fakeS3{endlessTruncated: true}
	_, err := storeWith(client, t.TempDir()).Status(context.Background(), "floci", "observability", testBackend(), nil)
	if err == nil || !strings.Contains(err.Error(), "did not converge") {
		t.Fatalf("err = %v, want pagination convergence error", err)
	}
}

func TestPurgePaginationDoesNotConverge(t *testing.T) {
	client := &fakeS3{endlessTruncated: true}
	_, err := storeWith(client, t.TempDir()).Purge(context.Background(), "floci", "observability", testBackend(), nil)
	if err == nil || !strings.Contains(err.Error(), "did not converge") {
		t.Fatalf("err = %v, want pagination convergence error", err)
	}
	if client.bucketDeleted {
		t.Error("bucket delete should not run when version listing never converges")
	}
}

func TestPurgeRemovesLocalSnapshots(t *testing.T) {
	dir := t.TempDir()
	folder := filepath.Join(dir, "observability", "floci")
	if err := os.MkdirAll(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"latest.tfstate", "20261206.tfstate", "notes.txt"} {
		if err := os.WriteFile(filepath.Join(folder, name), []byte("{}"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	client := &fakeS3{pages: []purgePage{{
		versions: []s3types.ObjectVersion{{Key: aws.String("observability/floci/terraform.tfstate"), VersionId: aws.String("v1")}},
	}}}

	outcome, err := storeWith(client, dir).Purge(context.Background(), "floci", "observability", testBackend(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if outcome.LocalSnapshots != 2 {
		t.Errorf("local snapshots = %d, want 2", outcome.LocalSnapshots)
	}
	if _, err := os.Stat(folder); !os.IsNotExist(err) {
		t.Errorf("local snapshot dir should be removed, stat err = %v", err)
	}
	joined := strings.Join(outcome.Notes, "\n")
	if !strings.Contains(joined, "removed 2 local snapshots for observability/floci") {
		t.Errorf("notes = %v, want the local removal note", outcome.Notes)
	}
}

func TestStatusCountsLedgerVersions(t *testing.T) {
	client := &fakeS3{pages: []purgePage{{
		versions: []s3types.ObjectVersion{
			{Key: aws.String("observability/floci/terraform.tfstate"), VersionId: aws.String("v1")},
			{Key: aws.String("observability/floci/terraform.tfstate"), VersionId: aws.String("v2")},
			{Key: aws.String("other/key"), VersionId: aws.String("v3")},
		},
		markers: []s3types.DeleteMarkerEntry{{Key: aws.String("observability/floci/terraform.tfstate"), VersionId: aws.String("m1")}},
	}}}

	status, err := storeWith(client, t.TempDir()).Status(context.Background(), "floci", "observability", testBackend(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if status.Versions != 3 {
		t.Errorf("versions = %d, want 3 (ledger versions + marker, other keys ignored)", status.Versions)
	}
}

func TestAwsPlaneNeedsNoLocalSnapshots(t *testing.T) {
	client := &fakeS3{objectHeadErr: missingLedger()}
	backend := testBackend()
	backend.Endpoint = ""
	store := storeWith(client, t.TempDir())

	notes, err := store.Restore(context.Background(), "aws", "observability", backend, nil)
	if err != nil || len(notes) != 0 {
		t.Fatalf("restore notes = %v, err = %v", notes, err)
	}
	notes, err = store.Snapshot(context.Background(), "aws", "observability", backend, nil)
	if err != nil || len(notes) != 0 {
		t.Fatalf("snapshot notes = %v, err = %v", notes, err)
	}
	if client.headKey != "" || client.getKey != "" {
		t.Errorf("AWS plane must not read S3 objects: head = %q, get = %q", client.headKey, client.getKey)
	}
}
