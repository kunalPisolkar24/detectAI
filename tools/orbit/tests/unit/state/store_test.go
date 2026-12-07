package state_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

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
	writeSnapshot(t, dir, "observability", "floci", validState, `{"slug":"observability","plane":"floci"}`)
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

func TestRestoreWithoutSnapshotWarns(t *testing.T) {
	client := &fakeS3{objectHeadErr: missingLedger()}
	notes, err := storeWith(client, t.TempDir()).Restore(context.Background(), "floci", "observability", testBackend(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(notes) != 1 || !strings.Contains(notes[0], "no local snapshot exists") {
		t.Fatalf("notes = %v", notes)
	}
	if client.putKey != "" {
		t.Errorf("nothing should be written without a snapshot: %q", client.putKey)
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
	timestamped := filepath.Join(dir, "observability", "floci", "20261206-120000.tfstate")
	if _, err := os.Stat(timestamped); err != nil {
		t.Errorf("timestamped snapshot missing: %v", err)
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
	path := writeSnapshot(t, dir, "observability", "floci", validState, `{"slug":"observability","plane":"floci"}`)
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
	if err == nil || !strings.Contains(err.Error(), "docker start floci") {
		t.Fatalf("err = %v, want the floci hint", err)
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
