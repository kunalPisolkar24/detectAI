package state

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"

	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/driver"
)

const keepSnapshots = 10

// maxVersionListPages bounds version-list pagination so a misbehaving
// emulator returning fresh truncation markers forever cannot loop a
// status or purge run indefinitely.
const maxVersionListPages = 1000

type snapshotMeta struct {
	Project string `json:"project"`
	Slug    string `json:"slug"`
	Plane   string `json:"plane"`
	Serial  int    `json:"serial"`
	SavedAt string `json:"saved_at"`
}

type LedgerStore struct {
	NewClient func(plane string, backend driver.Backend, env map[string]string) (Client, error)
	Dir       string
	Project   string
	Now       func() time.Time
}

// ProjectRoot returns the per-project orbit data directory:
// $XDG_DATA_HOME/orbit/<project>, or ~/.local/share/orbit/<project> when
// XDG_DATA_HOME is unset.
func ProjectRoot(project string) (string, error) {
	base := os.Getenv("XDG_DATA_HOME")
	if base == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("locate home directory: %w", err)
		}
		base = filepath.Join(home, ".local", "share")
	}
	return filepath.Join(base, "orbit", project), nil
}

func NewLedgerStore(project string) (*LedgerStore, error) {
	if !validPathComponent(project) {
		return nil, fmt.Errorf("invalid project %q", project)
	}
	root, err := ProjectRoot(project)
	if err != nil {
		return nil, err
	}
	if err := migrateLegacyState(root); err != nil {
		return nil, err
	}
	return &LedgerStore{
		NewClient: newClient,
		Dir:       filepath.Join(root, "state"),
		Project:   project,
		Now:       func() time.Time { return time.Now().UTC() },
	}, nil
}

// migrateLegacyState renames the pre-project snapshot directory
// (<data>/orbit/state) to <data>/orbit/<project>/state on first use. When
// the target already exists both trees are left alone so neither project's
// snapshots are silently merged or discarded.
func migrateLegacyState(root string) error {
	legacy := filepath.Join(filepath.Dir(root), "state")
	target := filepath.Join(root, "state")
	info, err := os.Stat(legacy)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("inspect legacy state directory %s: %w", legacy, err)
	}
	if !info.IsDir() {
		return nil
	}
	if _, err := os.Stat(target); err == nil {
		return nil
	} else if !os.IsNotExist(err) {
		return fmt.Errorf("inspect state directory %s: %w", target, err)
	}
	if err := os.MkdirAll(root, 0o700); err != nil {
		return fmt.Errorf("create project state directory %s: %w", root, err)
	}
	if err := os.Rename(legacy, target); err != nil {
		return fmt.Errorf("migrate legacy state directory %s to %s: %w", legacy, target, err)
	}
	return nil
}

func validPathComponent(value string) bool {
	return value != "" && value != "." && value != ".." && !strings.ContainsAny(value, `/\`) && filepath.Base(value) == value
}

func (s *LedgerStore) validateStore(slug, plane string) error {
	if s.Dir == "" {
		return fmt.Errorf("state snapshot directory is not configured")
	}
	if s.Project != "" && !validPathComponent(s.Project) {
		return fmt.Errorf("invalid project %q", s.Project)
	}
	if !validPathComponent(slug) {
		return fmt.Errorf("invalid stack slug %q", slug)
	}
	if !validPathComponent(plane) {
		return fmt.Errorf("invalid plane %q", plane)
	}
	return nil
}

func (s *LedgerStore) Restore(ctx context.Context, plane, slug string, backend driver.Backend, env map[string]string) ([]string, error) {
	if backend.Endpoint == "" {
		return nil, nil
	}
	if err := s.validateStore(slug, plane); err != nil {
		return nil, err
	}
	client, err := s.NewClient(plane, backend, env)
	if err != nil {
		return nil, err
	}
	_, err = client.HeadObject(ctx, &s3.HeadObjectInput{
		Bucket: aws.String(backend.Bucket),
		Key:    aws.String(backend.Key),
	})
	if err == nil {
		return nil, nil
	}
	if !isNotFound(err) {
		return nil, fmt.Errorf("read state ledger %s/%s: %w", backend.Bucket, backend.Key, err)
	}

	latest := s.latestPath(slug, plane)
	state, err := os.ReadFile(latest)
	if os.IsNotExist(err) {
		// No ledger and no snapshot: the stack is simply empty. The
		// next run recreates the bucket and starts from scratch.
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read local snapshot %s: %w", latest, err)
	}
	if err := validateState(state); err != nil {
		return nil, fmt.Errorf("local snapshot %s: %w", latest, err)
	}
	if err := validateMeta(latest, s.Project, slug, plane, state); err != nil {
		return nil, err
	}
	_, err = client.PutObject(ctx, &s3.PutObjectInput{
		Bucket:      aws.String(backend.Bucket),
		Key:         aws.String(backend.Key),
		Body:        bytes.NewReader(state),
		IfNoneMatch: aws.String("*"),
	})
	if err != nil {
		return nil, fmt.Errorf("restore state ledger %s/%s: %w", backend.Bucket, backend.Key, err)
	}
	return []string{fmt.Sprintf("note: state ledger is empty after emulator restart; restoring %s", latest)}, nil
}

type SnapshotInfo struct {
	Path    string
	Serial  int
	SavedAt string
	Latest  bool
	Invalid bool
}

type Status struct {
	Bucket        string
	Key           string
	LedgerPresent bool
	Snapshots     []SnapshotInfo
	Versions      int
}

func (s *LedgerStore) Status(ctx context.Context, plane, slug string, backend driver.Backend, env map[string]string) (Status, error) {
	status := Status{Bucket: backend.Bucket, Key: backend.Key}
	if err := s.validateStore(slug, plane); err != nil {
		return status, err
	}
	client, err := s.NewClient(plane, backend, env)
	if err != nil {
		return status, err
	}
	_, err = client.HeadObject(ctx, &s3.HeadObjectInput{
		Bucket: aws.String(backend.Bucket),
		Key:    aws.String(backend.Key),
	})
	switch {
	case err == nil:
		status.LedgerPresent = true
	case isNotFound(err):
	default:
		return status, fmt.Errorf("read state ledger %s/%s: %w", backend.Bucket, backend.Key, err)
	}

	versions, err := countLedgerVersions(ctx, client, backend)
	if err != nil {
		return status, err
	}
	status.Versions = versions

	dir := filepath.Join(s.Dir, slug, plane)
	entries, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return status, nil
	}
	if err != nil {
		return status, fmt.Errorf("list snapshots in %s: %w", dir, err)
	}
	type located struct {
		info SnapshotInfo
		mod  time.Time
	}
	var found []located
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".tfstate") {
			continue
		}
		path := filepath.Join(dir, entry.Name())
		info, err := entry.Info()
		if err != nil {
			return status, fmt.Errorf("stat snapshot %s: %w", path, err)
		}
		snapshot := SnapshotInfo{Path: path, Latest: entry.Name() == "latest.tfstate"}
		if meta, err := readMeta(path); err == nil {
			snapshot.Serial = meta.Serial
			snapshot.SavedAt = meta.SavedAt
		}
		// Surface provenance problems instead of listing unrestorable
		// snapshots as healthy.
		if data, err := os.ReadFile(path); err != nil || validateMeta(path, s.Project, slug, plane, data) != nil {
			snapshot.Invalid = true
		}
		found = append(found, located{info: snapshot, mod: info.ModTime()})
	}
	slices.SortFunc(found, func(a, b located) int {
		if a.info.Latest != b.info.Latest {
			if a.info.Latest {
				return -1
			}
			return 1
		}
		return b.mod.Compare(a.mod)
	})
	for _, item := range found {
		status.Snapshots = append(status.Snapshots, item.info)
	}
	return status, nil
}

func countLedgerVersions(ctx context.Context, client Client, backend driver.Backend) (int, error) {
	count := 0
	var keyMarker, versionIDMarker *string
	seenMarkers := map[string]bool{}
	for pages := 0; ; pages++ {
		if pages >= maxVersionListPages {
			return 0, fmt.Errorf("list state versions in %s: pagination did not converge after %d pages", backend.Bucket, maxVersionListPages)
		}
		if err := ctx.Err(); err != nil {
			return 0, fmt.Errorf("list state versions in %s: %w", backend.Bucket, err)
		}
		page, err := client.ListObjectVersions(ctx, &s3.ListObjectVersionsInput{
			Bucket:          aws.String(backend.Bucket),
			Prefix:          aws.String(backend.Key),
			KeyMarker:       keyMarker,
			VersionIdMarker: versionIDMarker,
		})
		if err != nil {
			if isNotFound(err) {
				return 0, nil
			}
			return 0, fmt.Errorf("list state versions in %s: %w", backend.Bucket, err)
		}
		for _, version := range page.Versions {
			if aws.ToString(version.Key) == backend.Key {
				count++
			}
		}
		for _, marker := range page.DeleteMarkers {
			if aws.ToString(marker.Key) == backend.Key {
				count++
			}
		}
		if page.IsTruncated == nil || !*page.IsTruncated {
			break
		}
		if page.NextKeyMarker == nil && page.NextVersionIdMarker == nil {
			return 0, fmt.Errorf("list state versions in %s: truncated response without continuation markers", backend.Bucket)
		}
		marker := aws.ToString(page.NextKeyMarker) + "\x00" + aws.ToString(page.NextVersionIdMarker)
		if seenMarkers[marker] {
			return 0, fmt.Errorf("list state versions in %s: repeated pagination marker", backend.Bucket)
		}
		seenMarkers[marker] = true
		keyMarker = page.NextKeyMarker
		versionIDMarker = page.NextVersionIdMarker
	}
	return count, nil
}

func readMeta(path string) (snapshotMeta, error) {
	data, err := os.ReadFile(strings.TrimSuffix(path, ".tfstate") + ".meta.json")
	if err != nil {
		return snapshotMeta{}, err
	}
	var meta snapshotMeta
	if err := json.Unmarshal(data, &meta); err != nil {
		return snapshotMeta{}, err
	}
	return meta, nil
}

func (s *LedgerStore) Backup(ctx context.Context, plane, slug string, backend driver.Backend, env map[string]string) ([]string, error) {
	return s.snapshot(ctx, plane, slug, backend, env)
}

func (s *LedgerStore) RestoreFrom(ctx context.Context, plane, slug string, backend driver.Backend, env map[string]string, path string, force bool) ([]string, error) {
	if err := s.validateStore(slug, plane); err != nil {
		return nil, err
	}
	if path == "" {
		path = s.latestPath(slug, plane)
	}
	state, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil, fmt.Errorf("snapshot %s does not exist: run a backup first", path)
	}
	if err != nil {
		return nil, fmt.Errorf("read local snapshot %s: %w", path, err)
	}
	if err := validateState(state); err != nil {
		return nil, fmt.Errorf("local snapshot %s: %w", path, err)
	}
	if err := validateMeta(path, s.Project, slug, plane, state); err != nil {
		return nil, err
	}

	client, err := s.NewClient(plane, backend, env)
	if err != nil {
		return nil, err
	}
	head, err := client.HeadObject(ctx, &s3.HeadObjectInput{
		Bucket: aws.String(backend.Bucket),
		Key:    aws.String(backend.Key),
	})
	absent := false
	switch {
	case err == nil && !force:
		return nil, fmt.Errorf("state ledger at %s/%s is not empty; confirm overwriting it deliberately", backend.Bucket, backend.Key)
	case err == nil:
	case isNotFound(err):
		absent = true
	default:
		return nil, fmt.Errorf("read state ledger %s/%s: %w", backend.Bucket, backend.Key, err)
	}
	put := &s3.PutObjectInput{
		Bucket: aws.String(backend.Bucket),
		Key:    aws.String(backend.Key),
		Body:   bytes.NewReader(state),
	}
	if absent {
		put.IfNoneMatch = aws.String("*")
	} else if head != nil && head.ETag != nil {
		// Conditional overwrite: fail if the ledger changed since HeadObject.
		put.IfMatch = head.ETag
	}
	if _, err := client.PutObject(ctx, put); err != nil {
		return nil, fmt.Errorf("restore state ledger %s/%s: %w", backend.Bucket, backend.Key, err)
	}
	return []string{fmt.Sprintf("note: restored %s -> %s/%s", path, backend.Bucket, backend.Key)}, nil
}

func (s *LedgerStore) Snapshot(ctx context.Context, plane, slug string, backend driver.Backend, env map[string]string) ([]string, error) {
	if backend.Endpoint == "" {
		return nil, nil
	}
	return s.snapshot(ctx, plane, slug, backend, env)
}

func (s *LedgerStore) snapshot(ctx context.Context, plane, slug string, backend driver.Backend, env map[string]string) ([]string, error) {
	if err := s.validateStore(slug, plane); err != nil {
		return nil, err
	}
	client, err := s.NewClient(plane, backend, env)
	if err != nil {
		return nil, err
	}
	output, err := client.GetObject(ctx, &s3.GetObjectInput{
		Bucket: aws.String(backend.Bucket),
		Key:    aws.String(backend.Key),
	})
	if err != nil {
		if isNotFoundCode(err) {
			return []string{fmt.Sprintf("note: no state ledger at %s/%s; nothing to save", backend.Bucket, backend.Key)}, nil
		}
		return nil, fmt.Errorf("read state ledger %s/%s: %w", backend.Bucket, backend.Key, err)
	}
	if output.Body == nil {
		return nil, fmt.Errorf("read state ledger %s/%s: empty response body", backend.Bucket, backend.Key)
	}
	defer output.Body.Close()
	state, err := io.ReadAll(output.Body)
	if err != nil {
		return nil, fmt.Errorf("read state ledger body: %w", err)
	}
	if err := validateState(state); err != nil {
		return nil, fmt.Errorf("state ledger: %w", err)
	}

	latest, serial, warning, err := s.save(slug, plane, state)
	if err != nil {
		return nil, err
	}
	notes := []string{fmt.Sprintf("note: saved local state snapshot %s (serial %d)", latest, serial)}
	if warning != "" {
		notes = append(notes, warning)
	}
	return notes, nil
}

func (s *LedgerStore) save(slug, plane string, state []byte) (string, int, string, error) {
	var doc struct {
		Serial int `json:"serial"`
	}
	if err := json.Unmarshal(state, &doc); err != nil {
		return "", 0, "", fmt.Errorf("decode state serial: %w", err)
	}

	dir := filepath.Join(s.Dir, slug, plane)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", 0, "", fmt.Errorf("create snapshot directory %s: %w", dir, err)
	}
	// Serialize saves per slug/plane so the state+meta pairs and the
	// latest promotion cannot interleave across processes.
	lockFile, err := os.OpenFile(filepath.Join(dir, ".lock"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return "", 0, "", fmt.Errorf("open snapshot lock: %w", err)
	}
	defer lockFile.Close()
	if err := syscall.Flock(int(lockFile.Fd()), syscall.LOCK_EX); err != nil {
		return "", 0, "", fmt.Errorf("lock snapshot directory: %w", err)
	}
	defer syscall.Flock(int(lockFile.Fd()), syscall.LOCK_UN)
	nowFn := time.Now().UTC
	if s.Now != nil {
		nowFn = s.Now
	}
	current := nowFn()
	// Sweep temp files orphaned by killed saves older than an hour.
	if entries, err := os.ReadDir(dir); err == nil {
		for _, entry := range entries {
			if !strings.HasPrefix(entry.Name(), ".tmp-") {
				continue
			}
			if info, err := entry.Info(); err == nil && current.Sub(info.ModTime()) > time.Hour {
				os.Remove(filepath.Join(dir, entry.Name()))
			}
		}
	}
	path := filepath.Join(dir, current.Format("20060102-150405.000000000")+".tfstate")
	for i := 2; ; i++ {
		if _, err := os.Stat(path); os.IsNotExist(err) {
			break
		} else if err != nil {
			return "", 0, "", fmt.Errorf("stat snapshot %s: %w", path, err)
		}
		path = filepath.Join(dir, fmt.Sprintf("%s-%d.tfstate", current.Format("20060102-150405.000000000"), i))
	}
	if err := atomicWrite(path, state, 0o600); err != nil {
		return "", 0, "", fmt.Errorf("write snapshot %s: %w", path, err)
	}
	meta, err := json.MarshalIndent(snapshotMeta{
		Project: s.Project,
		Slug:    slug,
		Plane:   plane,
		Serial:  doc.Serial,
		SavedAt: current.Format(time.RFC3339),
	}, "", "  ")
	if err != nil {
		return "", 0, "", fmt.Errorf("encode snapshot metadata: %w", err)
	}
	meta = append(meta, '\n')
	if err := atomicWrite(strings.TrimSuffix(path, ".tfstate")+".meta.json", meta, 0o600); err != nil {
		return "", 0, "", fmt.Errorf("write snapshot metadata: %w", err)
	}

	latest := s.latestPath(slug, plane)
	if err := atomicWrite(latest, state, 0o600); err != nil {
		return "", 0, "", fmt.Errorf("write latest snapshot %s: %w", latest, err)
	}
	if err := atomicWrite(strings.TrimSuffix(latest, ".tfstate")+".meta.json", meta, 0o600); err != nil {
		return "", 0, "", fmt.Errorf("write latest snapshot metadata: %w", err)
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", 0, "", fmt.Errorf("list snapshots in %s: %w", dir, err)
	}
	var older []string
	for _, entry := range entries {
		name := entry.Name()
		if name != "latest.tfstate" && strings.HasSuffix(name, ".tfstate") {
			older = append(older, name)
		}
	}
	slices.Sort(older)
	slices.Reverse(older)
	var warning string
	for _, name := range older[min(len(older), keepSnapshots):] {
		for _, suffix := range []string{".tfstate", ".meta.json"} {
			target := filepath.Join(dir, strings.TrimSuffix(name, ".tfstate")+suffix)
			if err := os.Remove(target); err != nil && !os.IsNotExist(err) && warning == "" {
				// The snapshot itself is safely written; a prune failure
				// must not fail an otherwise-good save.
				warning = fmt.Sprintf("warning: could not prune old snapshot %s: %v", target, err)
			}
		}
	}
	return latest, doc.Serial, warning, nil
}

func (s *LedgerStore) latestPath(slug, plane string) string {
	return filepath.Join(s.Dir, slug, plane, "latest.tfstate")
}

func validateState(state []byte) error {
	var doc map[string]json.RawMessage
	if err := json.Unmarshal(state, &doc); err != nil {
		return fmt.Errorf("not valid JSON: %w", err)
	}
	if _, ok := doc["version"]; !ok {
		return fmt.Errorf("not a Terraform state file")
	}
	rawSerial, ok := doc["serial"]
	if !ok {
		return fmt.Errorf("not a Terraform state file: missing serial")
	}
	var serial int
	if err := json.Unmarshal(rawSerial, &serial); err != nil {
		return fmt.Errorf("not a Terraform state file: serial is not a number")
	}
	raw, ok := doc["resources"]
	if !ok || len(bytes.TrimSpace(raw)) == 0 || bytes.TrimSpace(raw)[0] != '[' {
		return fmt.Errorf("not a Terraform state file")
	}
	var resources []json.RawMessage
	if err := json.Unmarshal(raw, &resources); err != nil {
		return fmt.Errorf("not a Terraform state file")
	}
	return nil
}

func validateMeta(path, project, slug, plane string, state []byte) error {
	data, err := os.ReadFile(strings.TrimSuffix(path, ".tfstate") + ".meta.json")
	if os.IsNotExist(err) {
		return fmt.Errorf("snapshot %s has no metadata file; refusing to restore a state file without provenance: the .meta.json written beside it by orbit is required", path)
	}
	if err != nil {
		return fmt.Errorf("read snapshot metadata: %w", err)
	}
	var meta snapshotMeta
	if err := json.Unmarshal(data, &meta); err != nil {
		return fmt.Errorf("invalid snapshot metadata: %w", err)
	}
	if meta.Project != "" && meta.Project != project {
		return fmt.Errorf("snapshot belongs to project %q, not %q", meta.Project, project)
	}
	if meta.Slug != slug {
		return fmt.Errorf("snapshot belongs to stack %q, not %q", meta.Slug, slug)
	}
	if meta.Plane != plane {
		return fmt.Errorf("snapshot belongs to plane %q, not %q", meta.Plane, plane)
	}
	var doc struct {
		Serial int `json:"serial"`
	}
	if err := json.Unmarshal(state, &doc); err != nil {
		return fmt.Errorf("invalid snapshot state: %w", err)
	}
	if meta.Serial != doc.Serial {
		return fmt.Errorf("snapshot metadata serial %d does not match state serial %d; the pair may be stale or mismatched", meta.Serial, doc.Serial)
	}
	return nil
}

func atomicWrite(path string, data []byte, perm os.FileMode) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".tmp-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	defer os.Remove(name)
	if err := tmp.Chmod(perm); err != nil {
		tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(name, path); err != nil {
		return err
	}
	if dir, err := os.Open(filepath.Dir(path)); err == nil {
		dir.Sync()
		dir.Close()
	}
	return nil
}
