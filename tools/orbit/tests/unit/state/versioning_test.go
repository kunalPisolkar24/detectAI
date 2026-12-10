package state_test

import (
	"context"
	"testing"

	s3types "github.com/aws/aws-sdk-go-v2/service/s3/types"
)

func TestExistingUnversionedBucketIsRepaired(t *testing.T) {
	client := &fakeS3{versionStatus: s3types.BucketVersioningStatusSuspended}
	if err := ensurerWith(client).Ensure(context.Background(), "floci", testBackend(), nil); err != nil {
		t.Fatal(err)
	}
	if client.createInput != nil {
		t.Errorf("existing bucket should not be recreated: %+v", client.createInput)
	}
	if client.versionInput == nil {
		t.Fatal("unversioned existing bucket should have versioning enabled")
	}
	if client.versionInput.VersioningConfiguration == nil ||
		client.versionInput.VersioningConfiguration.Status != s3types.BucketVersioningStatusEnabled {
		t.Errorf("versioning = %+v, want Enabled", client.versionInput.VersioningConfiguration)
	}
}
