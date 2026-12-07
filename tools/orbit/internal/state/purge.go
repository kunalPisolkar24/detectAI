package state

import (
	"context"
	"fmt"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"

	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/driver"
)

func (s *LedgerStore) Purge(ctx context.Context, plane, _ string, backend driver.Backend, env map[string]string) ([]string, error) {
	client, err := s.NewClient(plane, backend, env)
	if err != nil {
		return nil, err
	}

	count := 0
	var keyMarker, versionIDMarker *string
	for {
		page, err := client.ListObjectVersions(ctx, &s3.ListObjectVersionsInput{
			Bucket:          aws.String(backend.Bucket),
			KeyMarker:       keyMarker,
			VersionIdMarker: versionIDMarker,
		})
		if err != nil {
			if isNotFound(err) {
				return []string{fmt.Sprintf("note: state bucket %s is already gone", backend.Bucket)}, nil
			}
			return nil, fmt.Errorf("list versions in state bucket %s: %w", backend.Bucket, err)
		}
		for _, version := range page.Versions {
			if err := deleteVersion(ctx, client, backend.Bucket, version.Key, version.VersionId); err != nil {
				return nil, err
			}
			count++
		}
		for _, marker := range page.DeleteMarkers {
			if err := deleteVersion(ctx, client, backend.Bucket, marker.Key, marker.VersionId); err != nil {
				return nil, err
			}
			count++
		}
		if page.IsTruncated == nil || !*page.IsTruncated {
			break
		}
		if page.NextKeyMarker == nil && page.NextVersionIdMarker == nil {
			break
		}
		keyMarker = page.NextKeyMarker
		versionIDMarker = page.NextVersionIdMarker
	}

	if _, err := client.DeleteBucket(ctx, &s3.DeleteBucketInput{Bucket: aws.String(backend.Bucket)}); err != nil {
		return nil, fmt.Errorf("delete state bucket %s: %w", backend.Bucket, err)
	}
	return []string{fmt.Sprintf("purged state bucket %s (%d object versions)", backend.Bucket, count)}, nil
}

func deleteVersion(ctx context.Context, client Client, bucket string, key, versionID *string) error {
	_, err := client.DeleteObject(ctx, &s3.DeleteObjectInput{
		Bucket:    aws.String(bucket),
		Key:       key,
		VersionId: versionID,
	})
	if err != nil {
		return fmt.Errorf("delete %s version %s: %w", aws.ToString(key), aws.ToString(versionID), err)
	}
	return nil
}
