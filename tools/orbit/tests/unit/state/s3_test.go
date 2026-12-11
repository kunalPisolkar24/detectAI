package state_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	s3types "github.com/aws/aws-sdk-go-v2/service/s3/types"
	"github.com/aws/smithy-go"

	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/driver"
	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/state"
)

type fakeS3 struct {
	headErr       error
	createErr     error
	versionErr    error
	versionGetErr error
	versionStatus s3types.BucketVersioningStatus
	headCalls     []string
	createInput   *s3.CreateBucketInput
	versionInput  *s3.PutBucketVersioningInput

	objectHeadErr error
	objectBody    []byte
	putBody       []byte
	headKey       string
	getKey        string
	putKey        string

	pages         []purgePage
	listCalls     int
	listErr       error
	deleted       []string
	bucketDeleted bool

	endlessTruncated bool
}

type purgePage struct {
	versions  []s3types.ObjectVersion
	markers   []s3types.DeleteMarkerEntry
	truncated bool
	nextKey   string
	nextVid   string
}

func (f *fakeS3) HeadBucket(_ context.Context, params *s3.HeadBucketInput, _ ...func(*s3.Options)) (*s3.HeadBucketOutput, error) {
	f.headCalls = append(f.headCalls, aws.ToString(params.Bucket))
	return &s3.HeadBucketOutput{}, f.headErr
}

func (f *fakeS3) CreateBucket(_ context.Context, params *s3.CreateBucketInput, _ ...func(*s3.Options)) (*s3.CreateBucketOutput, error) {
	f.createInput = params
	return &s3.CreateBucketOutput{}, f.createErr
}

func (f *fakeS3) PutBucketVersioning(_ context.Context, params *s3.PutBucketVersioningInput, _ ...func(*s3.Options)) (*s3.PutBucketVersioningOutput, error) {
	f.versionInput = params
	return &s3.PutBucketVersioningOutput{}, f.versionErr
}

func (f *fakeS3) GetBucketVersioning(_ context.Context, _ *s3.GetBucketVersioningInput, _ ...func(*s3.Options)) (*s3.GetBucketVersioningOutput, error) {
	status := f.versionStatus
	if status == "" {
		status = s3types.BucketVersioningStatusEnabled
	}
	return &s3.GetBucketVersioningOutput{Status: status}, f.versionGetErr
}

func (f *fakeS3) HeadObject(_ context.Context, params *s3.HeadObjectInput, _ ...func(*s3.Options)) (*s3.HeadObjectOutput, error) {
	f.headKey = aws.ToString(params.Key)
	return &s3.HeadObjectOutput{}, f.objectHeadErr
}

func (f *fakeS3) GetObject(_ context.Context, params *s3.GetObjectInput, _ ...func(*s3.Options)) (*s3.GetObjectOutput, error) {
	f.getKey = aws.ToString(params.Key)
	if f.objectHeadErr != nil {
		return nil, f.objectHeadErr
	}
	return &s3.GetObjectOutput{Body: io.NopCloser(bytes.NewReader(f.objectBody))}, nil
}

func (f *fakeS3) PutObject(_ context.Context, params *s3.PutObjectInput, _ ...func(*s3.Options)) (*s3.PutObjectOutput, error) {
	f.putKey = aws.ToString(params.Key)
	f.putBody, _ = io.ReadAll(params.Body)
	return &s3.PutObjectOutput{}, nil
}

func (f *fakeS3) ListObjectVersions(_ context.Context, _ *s3.ListObjectVersionsInput, _ ...func(*s3.Options)) (*s3.ListObjectVersionsOutput, error) {
	if f.listErr != nil {
		return nil, f.listErr
	}
	if f.endlessTruncated {
		f.listCalls++
		marker := "k" + strconv.Itoa(f.listCalls)
		truncated := true
		return &s3.ListObjectVersionsOutput{
			IsTruncated:         &truncated,
			NextKeyMarker:       &marker,
			NextVersionIdMarker: &marker,
		}, nil
	}
	if f.listCalls >= len(f.pages) {
		return &s3.ListObjectVersionsOutput{}, nil
	}
	page := f.pages[f.listCalls]
	f.listCalls++
	output := &s3.ListObjectVersionsOutput{
		Versions:      page.versions,
		DeleteMarkers: page.markers,
		IsTruncated:   &page.truncated,
	}
	if page.nextKey != "" {
		output.NextKeyMarker = &page.nextKey
	}
	if page.nextVid != "" {
		output.NextVersionIdMarker = &page.nextVid
	}
	return output, nil
}

func (f *fakeS3) DeleteObject(_ context.Context, params *s3.DeleteObjectInput, _ ...func(*s3.Options)) (*s3.DeleteObjectOutput, error) {
	f.deleted = append(f.deleted, aws.ToString(params.Key)+"@"+aws.ToString(params.VersionId))
	return &s3.DeleteObjectOutput{}, nil
}

func (f *fakeS3) DeleteBucket(_ context.Context, _ *s3.DeleteBucketInput, _ ...func(*s3.Options)) (*s3.DeleteBucketOutput, error) {
	f.bucketDeleted = true
	return &s3.DeleteBucketOutput{}, nil
}

func ensurerWith(client state.Client) *state.S3Ensurer {
	return &state.S3Ensurer{NewClient: func(string, driver.Backend, map[string]string) (state.Client, error) {
		return client, nil
	}}
}

func missingBucket() error {
	return &smithy.OperationError{
		ServiceID:     "S3",
		OperationName: "HeadBucket",
		Err: &smithy.GenericAPIError{
			Code:    "NoSuchBucket",
			Message: "The specified bucket does not exist",
		},
	}
}

func testBackend() driver.Backend {
	return driver.Backend{
		Bucket:   "detectai-observability-tfstate-000000000000",
		Key:      "observability/floci/terraform.tfstate",
		Region:   "ap-southeast-2",
		Endpoint: "http://localhost:4566",
	}
}

func TestExistingBucketIsLeftAlone(t *testing.T) {
	client := &fakeS3{}
	if err := ensurerWith(client).Ensure(context.Background(), "floci", testBackend(), nil); err != nil {
		t.Fatal(err)
	}
	if len(client.headCalls) != 1 || client.headCalls[0] != testBackend().Bucket {
		t.Fatalf("head calls = %v", client.headCalls)
	}
	if client.createInput != nil || client.versionInput != nil {
		t.Errorf("existing bucket should not be written: %+v %+v", client.createInput, client.versionInput)
	}
}

func TestMissingBucketIsCreatedAndVersioned(t *testing.T) {
	client := &fakeS3{headErr: missingBucket()}
	if err := ensurerWith(client).Ensure(context.Background(), "floci", testBackend(), nil); err != nil {
		t.Fatal(err)
	}
	if client.createInput == nil || client.versionInput == nil {
		t.Fatalf("create = %+v, versioning = %+v", client.createInput, client.versionInput)
	}
	if got := aws.ToString(client.createInput.Bucket); got != testBackend().Bucket {
		t.Errorf("created bucket = %q", got)
	}
	configuration := client.createInput.CreateBucketConfiguration
	if configuration == nil || configuration.LocationConstraint != s3types.BucketLocationConstraintApSoutheast2 {
		t.Errorf("location constraint = %+v", configuration)
	}
	if client.versionInput.VersioningConfiguration == nil ||
		client.versionInput.VersioningConfiguration.Status != s3types.BucketVersioningStatusEnabled {
		t.Errorf("versioning = %+v", client.versionInput.VersioningConfiguration)
	}
}

func TestUsEast1OmitsLocationConstraint(t *testing.T) {
	client := &fakeS3{headErr: missingBucket()}
	backend := testBackend()
	backend.Region = "us-east-1"
	if err := ensurerWith(client).Ensure(context.Background(), "aws", backend, nil); err != nil {
		t.Fatal(err)
	}
	if client.createInput.CreateBucketConfiguration != nil {
		t.Errorf("location constraint = %+v, want nil", client.createInput.CreateBucketConfiguration)
	}
}

func TestWriteFailuresStopTheRun(t *testing.T) {
	want := errors.New("denied")
	for _, tc := range []struct {
		name  string
		fake  *fakeS3
		check func(*testing.T, *fakeS3)
	}{
		{"create", &fakeS3{headErr: missingBucket(), createErr: want}, func(t *testing.T, f *fakeS3) {
			if f.versionInput != nil {
				t.Error("versioning should not run after a failed create")
			}
		}},
		{"versioning", &fakeS3{headErr: missingBucket(), versionErr: want}, func(t *testing.T, f *fakeS3) {
			if f.createInput == nil {
				t.Error("create should have run")
			}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := ensurerWith(tc.fake).Ensure(context.Background(), "aws", testBackend(), nil)
			if !errors.Is(err, want) {
				t.Fatalf("err = %v, want %v", err, want)
			}
			tc.check(t, tc.fake)
		})
	}
}

func TestOtherHeadErrorDoesNotCreate(t *testing.T) {
	client := &fakeS3{headErr: &smithy.GenericAPIError{Code: "AccessDenied", Message: "denied"}}
	err := ensurerWith(client).Ensure(context.Background(), "floci", testBackend(), nil)
	if errors.Is(err, state.ErrEmulatorUnreachable) {
		t.Fatalf("err = %v, AccessDenied must not be mislabelled as emulator unreachable", err)
	}
	if !errors.Is(err, client.headErr) {
		t.Errorf("the SDK cause should stay in the error chain: %v", err)
	}
	if client.createInput != nil {
		t.Errorf("should not create after a non-404 head error: %+v", client.createInput)
	}
}

func TestClientUsesPathStyleAndCredentialOverlay(t *testing.T) {
	type request struct {
		path          string
		authorization string
	}
	var requests []request
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests = append(requests, request{path: r.URL.Path, authorization: r.Header.Get("Authorization")})
		if r.Method == http.MethodHead {
			w.Header().Set("x-amz-error-code", "NoSuchBucket")
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	backend := testBackend()
	backend.Endpoint = server.URL
	err := state.NewS3().Ensure(context.Background(), "floci", backend, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(requests) == 0 {
		t.Fatal("no requests reached the emulator")
	}
	for _, got := range requests {
		if got.path != "/"+backend.Bucket && got.path != "/"+backend.Bucket+"/" {
			t.Errorf("path = %q, want path-style %q", got.path, "/"+backend.Bucket)
		}
		if !strings.Contains(got.authorization, "Credential=test/") {
			t.Errorf("authorization = %q, want the floci test credentials", got.authorization)
		}
	}
}

func TestClientUsesEnvCredentialsOnAws(t *testing.T) {
	var authorization string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authorization = r.Header.Get("Authorization")
		if r.Method == http.MethodHead {
			w.WriteHeader(http.StatusOK)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	backend := testBackend()
	backend.Endpoint = server.URL
	env := map[string]string{
		"AWS_ACCESS_KEY_ID":     "ASIAEXAMPLE",
		"AWS_SECRET_ACCESS_KEY": "secret",
		"AWS_SESSION_TOKEN":     "token",
	}
	if err := state.NewS3().Ensure(context.Background(), "aws", backend, env); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(authorization, "Credential=ASIAEXAMPLE/") {
		t.Errorf("authorization = %q, want the overlay credentials", authorization)
	}
}
