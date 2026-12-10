package state_test

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/aws/smithy-go"
	smithyhttp "github.com/aws/smithy-go/transport/http"
)

func TestRestoreFromWithoutMetadataRefused(t *testing.T) {
	dir := t.TempDir()
	path := writeSnapshot(t, dir, "observability", "floci", validState, "")
	client := &fakeS3{objectHeadErr: missingLedger()}
	_, err := storeWith(client, dir).RestoreFrom(context.Background(), "floci", "observability", testBackend(), nil, path, true)
	if err == nil || !strings.Contains(err.Error(), "no metadata") {
		t.Fatalf("err = %v, want missing-metadata refusal", err)
	}
	if client.putKey != "" {
		t.Errorf("nothing should be written: %q", client.putKey)
	}
}

func TestSnapshotGeneric404IsErrorNotNothingToSave(t *testing.T) {
	bare404 := &smithy.OperationError{
		ServiceID:     "S3",
		OperationName: "GetObject",
		Err: &smithyhttp.ResponseError{
			Response: &smithyhttp.Response{Response: &http.Response{StatusCode: 404}},
		},
	}
	client := &fakeS3{objectHeadErr: bare404}
	notes, err := storeWith(client, t.TempDir()).Snapshot(context.Background(), "floci", "observability", testBackend(), nil)
	if err == nil {
		t.Fatalf("err = nil, notes = %v; want error for bare 404", notes)
	}
	if strings.Contains(strings.Join(notes, " "), "nothing to save") {
		t.Errorf("notes = %v, must not claim nothing to save on a bare 404", notes)
	}
	if !errors.Is(err, bare404) && !strings.Contains(err.Error(), "404") && !strings.Contains(err.Error(), "read state ledger") {
		t.Errorf("err = %v", err)
	}
}
