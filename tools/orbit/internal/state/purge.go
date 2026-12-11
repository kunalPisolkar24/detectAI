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
	if err := s.validateStore(slug, plane); err != nil {
		return outcome, err
	}
	client, err := s.NewClient(plane, backend, env)
	if err != nil {
		return outcome, err
	}

	// Collect every version first, then delete: deleting while paginating
	// with key/version markers is fragile on emulators whose marker
	// semantics shift as objects disappear.
	type objectRef struct{ key, versionID *string }
	var refs []objectRef
	var keyMarker, versionIDMarker *string
	seenMarkers := map[string]bool{}
	for pages := 0; ; pages++ {
		if pages >= maxVersionListPages {
			return outcome, fmt.Errorf("list versions in state bucket %s: pagination did not converge after %d pages", backend.Bucket, maxVersionListPages)
		}
		if err := ctx.Err(); err != nil {
			return outcome, fmt.Errorf("list versions in state bucket %s: %w", backend.Bucket, err)
		}
		// Scope to this stack's key prefix (slug/...): the bucket is
		// per-slug, but anything outside the prefix is not ours to delete.
		prefix := backend.Key
		if i := strings.Index(prefix, "/"); i >= 0 {
			prefix = prefix[:i+1]
		}
		page, err := client.ListObjectVersions(ctx, &s3.ListObjectVersionsInput{
			Bucket:          aws.String(backend.Bucket),
			Prefix:          aws.String(prefix),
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
			if strings.HasPrefix(aws.ToString(version.Key), prefix) {
				refs = append(refs, objectRef{key: version.Key, versionID: version.VersionId})
			}
		}
		for _, marker := range page.DeleteMarkers {
			if strings.HasPrefix(aws.ToString(marker.Key), prefix) {
				refs = append(refs, objectRef{key: marker.Key, versionID: marker.VersionId})
			}
		}
		if page.IsTruncated == nil || !*page.IsTruncated {
			break
		}
		if page.NextKeyMarker == nil && page.NextVersionIdMarker == nil {
			return outcome, fmt.Errorf("list versions in state bucket %s: truncated response without continuation markers", backend.Bucket)
		}
		marker := aws.ToString(page.NextKeyMarker) + "\x00" + aws.ToString(page.NextVersionIdMarker)
		if seenMarkers[marker] {
			return outcome, fmt.Errorf("list versions in state bucket %s: repeated pagination marker", backend.Bucket)
		}
		seenMarkers[marker] = true
		keyMarker = page.NextKeyMarker
		versionIDMarker = page.NextVersionIdMarker
	}
	count := 0
	for _, ref := range refs {
		if err := deleteVersion(ctx, client, backend.Bucket, ref.key, ref.versionID); err != nil {
			outcome.Versions = count
			return outcome, err
		}
		count++
		outcome.Versions = count
	}

	if _, err := client.DeleteBucket(ctx, &s3.DeleteBucketInput{Bucket: aws.String(backend.Bucket)}); err != nil {
		return outcome, fmt.Errorf("delete state bucket %s: %w", backend.Bucket, err)
	}
	outcome.Notes = append(outcome.Notes, fmt.Sprintf("purged state bucket %s (%d object versions)", backend.Bucket, count))
	if err := s.removeLocalSnapshots(&outcome, plane, slug); err != nil {
		return outcome, err
	}
	return outcome, nil
}

// RemoveLocalSnapshots deletes every local snapshot for a stack/plane and
// reports how many were removed.
func (s *LedgerStore) RemoveLocalSnapshots(plane, slug string) (int, error) {
	if err := s.validateStore(slug, plane); err != nil {
		return 0, err
	}
	var outcome PurgeOutcome
	if err := s.removeLocalSnapshots(&outcome, plane, slug); err != nil {
		return outcome.LocalSnapshots, err
	}
	return outcome.LocalSnapshots, nil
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
	outcome.LocalSnapshots = removed
	if err := os.RemoveAll(dir); err != nil {
		return fmt.Errorf("remove local snapshots in %s: %w", dir, err)
	}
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
