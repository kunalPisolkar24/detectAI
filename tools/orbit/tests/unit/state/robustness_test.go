package state_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTwoSavesAtSameInstantBothRetained(t *testing.T) {
	dir := t.TempDir()
	backend := testBackend()
	backend.Endpoint = ""
	client := &fakeS3{objectBody: []byte(validState)}
	store := storeWith(client, dir)
	for i := 0; i < 2; i++ {
		if _, err := store.Backup(context.Background(), "aws", "observability", backend, nil); err != nil {
			t.Fatal(err)
		}
	}
	entries, err := os.ReadDir(filepath.Join(dir, "observability", "aws"))
	if err != nil {
		t.Fatal(err)
	}
	snapshots := 0
	for _, entry := range entries {
		if strings.HasSuffix(entry.Name(), ".tfstate") && entry.Name() != "latest.tfstate" {
			snapshots++
		}
	}
	if snapshots != 2 {
		t.Errorf("timestamped snapshots = %d, want 2 (same-instant saves must not overwrite)", snapshots)
	}
}

func TestMarkerlessTruncationIsAnError(t *testing.T) {
	client := &fakeS3{
		objectHeadErr: missingLedger(),
		pages:         []purgePage{{truncated: true}},
	}
	_, err := storeWith(client, t.TempDir()).Status(context.Background(), "floci", "observability", testBackend(), nil)
	if err == nil || !strings.Contains(err.Error(), "without continuation markers") {
		t.Fatalf("err = %v, want markerless truncation error", err)
	}
}

func TestInvalidSlugRejected(t *testing.T) {
	client := &fakeS3{objectHeadErr: missingLedger()}
	_, err := storeWith(client, t.TempDir()).Status(context.Background(), "floci", "../escape", testBackend(), nil)
	if err == nil || !strings.Contains(err.Error(), "invalid stack slug") {
		t.Fatalf("err = %v, want invalid slug refusal", err)
	}
}
