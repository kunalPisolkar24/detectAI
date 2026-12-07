package state

import (
	"context"
	"errors"
	"fmt"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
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
	if err == nil {
		return nil
	}
	if !isNotFound(err) {
		if plane == "floci" {
			return fmt.Errorf("check that the emulator is reachable at %s (e.g. docker start floci): %w", backend.Endpoint, err)
		}
		return fmt.Errorf("head state bucket %s: %w", backend.Bucket, err)
	}

	create := &s3.CreateBucketInput{Bucket: aws.String(backend.Bucket)}
	if backend.Region != "" && backend.Region != "us-east-1" {
		create.CreateBucketConfiguration = &s3types.CreateBucketConfiguration{
			LocationConstraint: s3types.BucketLocationConstraint(backend.Region),
		}
	}
	if _, err := client.CreateBucket(ctx, create); err != nil {
		return fmt.Errorf("create state bucket %s: %w", backend.Bucket, err)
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
	var apiErr smithy.APIError
	if errors.As(err, &apiErr) {
		code := apiErr.ErrorCode()
		if code == "NoSuchBucket" || code == "NoSuchKey" || code == "NotFound" {
			return true
		}
	}
	var responseErr *smithyhttp.ResponseError
	return errors.As(err, &responseErr) && responseErr.HTTPStatusCode() == 404
}

func newClient(plane string, backend driver.Backend, env map[string]string) (Client, error) {
	overrides := carrier.FlociCredentials(plane)
	if overrides == nil {
		overrides = env
	}
	cfg := aws.Config{
		Region: backend.Region,
		Credentials: credentials.NewStaticCredentialsProvider(
			overrides["AWS_ACCESS_KEY_ID"],
			overrides["AWS_SECRET_ACCESS_KEY"],
			overrides["AWS_SESSION_TOKEN"],
		),
	}
	var opts []func(*s3.Options)
	if backend.Endpoint != "" {
		opts = append(opts, func(o *s3.Options) {
			o.BaseEndpoint = aws.String(backend.Endpoint)
			o.UsePathStyle = true
		})
	}
	return s3.NewFromConfig(cfg, opts...), nil
}
