package state

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/aws/retry"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	s3types "github.com/aws/aws-sdk-go-v2/service/s3/types"
	"github.com/aws/smithy-go"
	smithyhttp "github.com/aws/smithy-go/transport/http"

	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/carrier"
	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/driver"
)

type Client interface {
	HeadBucket(ctx context.Context, params *s3.HeadBucketInput, optFns ...func(*s3.Options)) (*s3.HeadBucketOutput, error)
	CreateBucket(ctx context.Context, params *s3.CreateBucketInput, optFns ...func(*s3.Options)) (*s3.CreateBucketOutput, error)
	PutBucketVersioning(ctx context.Context, params *s3.PutBucketVersioningInput, optFns ...func(*s3.Options)) (*s3.PutBucketVersioningOutput, error)
	GetBucketVersioning(ctx context.Context, params *s3.GetBucketVersioningInput, optFns ...func(*s3.Options)) (*s3.GetBucketVersioningOutput, error)
	HeadObject(ctx context.Context, params *s3.HeadObjectInput, optFns ...func(*s3.Options)) (*s3.HeadObjectOutput, error)
	GetObject(ctx context.Context, params *s3.GetObjectInput, optFns ...func(*s3.Options)) (*s3.GetObjectOutput, error)
	PutObject(ctx context.Context, params *s3.PutObjectInput, optFns ...func(*s3.Options)) (*s3.PutObjectOutput, error)
	ListObjectVersions(ctx context.Context, params *s3.ListObjectVersionsInput, optFns ...func(*s3.Options)) (*s3.ListObjectVersionsOutput, error)
	DeleteObject(ctx context.Context, params *s3.DeleteObjectInput, optFns ...func(*s3.Options)) (*s3.DeleteObjectOutput, error)
	DeleteBucket(ctx context.Context, params *s3.DeleteBucketInput, optFns ...func(*s3.Options)) (*s3.DeleteBucketOutput, error)
}

type S3Ensurer struct {
	NewClient func(plane string, backend driver.Backend, env map[string]string) (Client, error)
}

func NewS3() *S3Ensurer {
	return &S3Ensurer{NewClient: newClient}
}

func (e *S3Ensurer) Ensure(ctx context.Context, plane string, backend driver.Backend, env map[string]string) error {
	client, err := e.NewClient(plane, backend, env)
	if err != nil {
		return err
	}

	_, err = client.HeadBucket(ctx, &s3.HeadBucketInput{Bucket: aws.String(backend.Bucket)})
	switch {
	case err == nil:
		versioning, verr := client.GetBucketVersioning(ctx, &s3.GetBucketVersioningInput{Bucket: aws.String(backend.Bucket)})
		if verr != nil {
			return fmt.Errorf("read versioning on state bucket %s: %w", backend.Bucket, verr)
		}
		if versioning.Status == s3types.BucketVersioningStatusEnabled {
			return nil
		}
		// Existing but unversioned/suspended bucket: repair below.
	case isNotFound(err):
		create := &s3.CreateBucketInput{Bucket: aws.String(backend.Bucket)}
		if backend.Region != "" && backend.Region != "us-east-1" {
			create.CreateBucketConfiguration = &s3types.CreateBucketConfiguration{
				LocationConstraint: s3types.BucketLocationConstraint(backend.Region),
			}
		}
		if _, err := client.CreateBucket(ctx, create); err != nil {
			return fmt.Errorf("create state bucket %s: %w", backend.Bucket, err)
		}
	default:
		if plane == "floci" && isConnectionError(err) {
			return emulatorUnreachable(backend.Endpoint, err)
		}
		return fmt.Errorf("head state bucket %s: %w", backend.Bucket, err)
	}

	versioning := &s3.PutBucketVersioningInput{
		Bucket: aws.String(backend.Bucket),
		VersioningConfiguration: &s3types.VersioningConfiguration{
			Status: s3types.BucketVersioningStatusEnabled,
		},
	}
	if _, err := client.PutBucketVersioning(ctx, versioning); err != nil {
		return fmt.Errorf("enable versioning on state bucket %s: %w", backend.Bucket, err)
	}
	return nil
}

func isNotFound(err error) bool {
	if isNotFoundCode(err) {
		return true
	}
	// HEAD existence checks (HeadBucket/HeadObject) legitimately surface a
	// bare 404 with no error body; that is a genuine "absent" signal there.
	var responseErr *smithyhttp.ResponseError
	return errors.As(err, &responseErr) && responseErr.HTTPStatusCode() == 404
}

// isNotFoundCode reports a positive API error code for a missing bucket or
// key. Use it wherever concluding "already gone" has destructive
// consequences (purge, snapshot): a bare HTTP 404 from a misconfigured
// endpoint or proxy must never be mistaken for a missing bucket.
func isNotFoundCode(err error) bool {
	var apiErr smithy.APIError
	if errors.As(err, &apiErr) {
		code := apiErr.ErrorCode()
		if code == "NoSuchBucket" || code == "NoSuchKey" || code == "NotFound" {
			return true
		}
	}
	return false
}

func isNoSuchBucket(err error) bool {
	var apiErr smithy.APIError
	return errors.As(err, &apiErr) && apiErr.ErrorCode() == "NoSuchBucket"
}

func isConnectionError(err error) bool {
	var opErr *net.OpError
	if errors.As(err, &opErr) {
		return true
	}
	text := err.Error()
	for _, marker := range []string{"connection refused", "dial tcp", "no such host", "i/o timeout", "connection reset"} {
		if strings.Contains(text, marker) {
			return true
		}
	}
	return false
}

func newClient(plane string, backend driver.Backend, env map[string]string) (Client, error) {
	cfg := aws.Config{
		Region:      backend.Region,
		Credentials: carrier.EnvCredentials(plane, env),
		HTTPClient:  &http.Client{Timeout: 60 * time.Second},
	}
	var opts []func(*s3.Options)
	if backend.Endpoint != "" {
		// Emulator calls are local: fail fast instead of stacking
		// long HTTP timeouts behind SDK retries on a fresh emulator.
		cfg.HTTPClient = &http.Client{Timeout: 15 * time.Second}
		cfg.Retryer = func() aws.Retryer {
			return retry.NewStandard(func(o *retry.StandardOptions) {
				o.MaxAttempts = 2
			})
		}
		opts = append(opts, func(o *s3.Options) {
			o.BaseEndpoint = aws.String(backend.Endpoint)
			o.UsePathStyle = true
		})
	}
	return s3.NewFromConfig(cfg, opts...), nil
}
