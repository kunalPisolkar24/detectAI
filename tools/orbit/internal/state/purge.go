package state

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"

	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/driver"
)

type PurgeOutcome struct {
	Notes          []string
	Versions       int
	LocalSnapshots int
	AlreadyGone    bool
}

func (s *LedgerStore) Purge(ctx context.Context, plane, slug string, backend driver.Backend, env map[string]string) (PurgeOutcome, error) {
	var outcome PurgeOutcome
	client, err := s.NewClient(plane, backend, env)
	if err != nil {
		return outcome, err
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
			if isNoSuchBucket(err) {
				outcome.AlreadyGone = true
				outcome.Notes = append(outcome.Notes, fmt.Sprintf("note: state bucket %s is already gone", backend.Bucket))
				if err := s.removeLocalSnapshots(&outcome, plane, slug); err != nil {
					return outcome, err
				}
				return outcome, nil
			}
			return outcome, fmt.Errorf("list versions in state bucket %s: %w", backend.Bucket, err)
		}
		for _, version := range page.Versions {
			if err := deleteVersion(ctx, client, backend.Bucket, version.Key, version.VersionId); err != nil {
				return outcome, err
			}
			count++
		}
		for _, marker := range page.DeleteMarkers {
			if err := deleteVersion(ctx, client, backend.Bucket, marker.Key, marker.VersionId); err != nil {
				return outcome, err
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
		return outcome, fmt.Errorf("delete state bucket %s: %w", backend.Bucket, err)
	}
	outcome.Versions = count
	outcome.Notes = append(outcome.Notes, fmt.Sprintf("purged state bucket %s (%d object versions)", backend.Bucket, count))
	if err := s.removeLocalSnapshots(&outcome, plane, slug); err != nil {
		return outcome, err
	}
	return outcome, nil
}

func (s *LedgerStore) removeLocalSnapshots(outcome *PurgeOutcome, plane, slug string) error {
	dir := filepath.Join(s.Dir, slug, plane)
	entries, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("list local snapshots in %s: %w", dir, err)
	}
	removed := 0
	for _, entry := range entries {
		if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".tfstate") {
			removed++
		}
	}
	if err := os.RemoveAll(dir); err != nil {
		return fmt.Errorf("remove local snapshots in %s: %w", dir, err)
	}
	outcome.LocalSnapshots = removed
	if removed > 0 {
		outcome.Notes = append(outcome.Notes, fmt.Sprintf("removed %d local snapshots for %s/%s", removed, slug, plane))
	}
	return nil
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
