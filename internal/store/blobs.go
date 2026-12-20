package store

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

func isValidSHA256(sha string) bool {
	if len(sha) != 64 {
		return false
	}
	for i := 0; i < len(sha); i++ {
		c := sha[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')) {
			return false
		}
	}
	return true
}

// BlobPath returns the sharded content-addressed blob path <Root()>/blobs/<sha[:2]>/<sha>.
func BlobPath(sha string) (string, error) {
	if !isValidSHA256(sha) {
		return "", fmt.Errorf("invalid blob digest %q", sha)
	}
	return filepath.Join(Root(), "blobs", sha[:2], sha), nil
}

// WriteSharedBlob atomically writes content to the sharded content-addressed blob pool if absent.
// Identical content across versions and sibling modules occupies exactly one file and one inode (DR-009).
func WriteSharedBlob(sha string, content []byte) error {
	dst, err := BlobPath(sha)
	if err != nil {
		return err
	}
	if _, err := os.Stat(dst); err == nil {
		return nil
	}
	dir := filepath.Dir(dst)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".blob-")
	if err != nil {
		return err
	}
	tmp := f.Name()
	if _, err := f.Write(content); err != nil {
		_ = f.Close()
		_ = os.Remove(tmp)
		return err
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, dst); err != nil {
		_ = os.Remove(tmp)
		// Another concurrent writer may have raced to create the same immutable digest.
		if _, serr := os.Stat(dst); serr == nil {
			return nil
		}
		return err
	}
	return nil
}

// OpenBlob opens a content-addressed blob from the shared sharded pool, falling back cleanly
// to the legacy per-version blobs/ directory.
func OpenBlob(versionDir, sha string) (*os.File, error) {
	if p, err := BlobPath(sha); err == nil {
		if f, oerr := os.Open(p); oerr == nil {
			return f, nil
		} else if !os.IsNotExist(oerr) {
			return nil, oerr
		}
	}
	if versionDir != "" && isValidSHA256(sha) {
		return os.Open(filepath.Join(versionDir, "blobs", sha))
	}
	return nil, os.ErrNotExist
}

// ReadBlob reads a content-addressed blob from the shared sharded pool, falling back cleanly
// to the legacy per-version blobs/ directory so existing stores upgrade seamlessly.
func ReadBlob(versionDir, sha string) ([]byte, error) {
	if p, err := BlobPath(sha); err == nil {
		if b, rerr := os.ReadFile(p); rerr == nil {
			return b, nil
		} else if !os.IsNotExist(rerr) {
			return nil, rerr
		}
	}
	if versionDir != "" && isValidSHA256(sha) {
		return os.ReadFile(filepath.Join(versionDir, "blobs", sha))
	}
	return nil, os.ErrNotExist
}

// ComputeContentRoot returns the deterministic pure-content Merkle commitment over a version's
// sorted (path, sha256, mimeType) entries (DR-009).
func ComputeContentRoot(paths map[string]entry) string {
	if len(paths) == 0 {
		return ""
	}
	names := make([]string, 0, len(paths))
	for p := range paths {
		names = append(names, p)
	}
	sort.Strings(names)
	h := sha256.New()
	for _, p := range names {
		e := paths[p]
		_, _ = h.Write([]byte(p))
		_, _ = h.Write([]byte{0})
		_, _ = h.Write([]byte(e.SHA256))
		_, _ = h.Write([]byte{0})
		_, _ = h.Write([]byte(e.MIMEType))
		_, _ = h.Write([]byte{'\n'})
	}
	return hex.EncodeToString(h.Sum(nil))
}

// GCBlobs performs mark-and-sweep garbage collection over <Root()>/blobs/, deleting unreferenced
// blobs whose modification time is older than grace. Safe against concurrent writes when grace > 0.
func GCBlobs(grace time.Duration) (int, error) {
	unlock, err := LockPath(filepath.Join(Root(), "gc.lock"))
	if err != nil {
		return 0, err
	}
	defer unlock()

	live := map[string]bool{}
	modRoot := filepath.Join(Root(), "modules")
	projects, _ := os.ReadDir(modRoot)
	for _, p := range projects {
		if !p.IsDir() {
			continue
		}
		mods, _ := os.ReadDir(filepath.Join(modRoot, p.Name()))
		for _, m := range mods {
			if !m.IsDir() {
				continue
			}
			vroot := filepath.Join(modRoot, p.Name(), m.Name(), "versions")
			vers, _ := os.ReadDir(vroot)
			for _, v := range vers {
				if !v.IsDir() || strings.HasPrefix(v.Name(), trashPrefix) {
					continue
				}
				var idx index
				if err := readJSON(filepath.Join(vroot, v.Name(), "index.json"), &idx); err != nil {
					continue
				}
				for _, e := range idx.Paths {
					if e.SHA256 != "" {
						live[e.SHA256] = true
					}
				}
			}
		}
	}

	cutoff := time.Now().Add(-grace)
	blobRoot := filepath.Join(Root(), "blobs")
	buckets, err := os.ReadDir(blobRoot)
	if os.IsNotExist(err) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	removed := 0
	var errs []error
	for _, b := range buckets {
		if !b.IsDir() || len(b.Name()) != 2 {
			continue
		}
		bdir := filepath.Join(blobRoot, b.Name())
		entries, rerr := os.ReadDir(bdir)
		if rerr != nil {
			errs = append(errs, rerr)
			continue
		}
		for _, ent := range entries {
			if ent.IsDir() || strings.HasPrefix(ent.Name(), ".") {
				continue
			}
			if live[ent.Name()] {
				continue
			}
			info, ierr := ent.Info()
			if ierr != nil {
				continue
			}
			if grace > 0 && info.ModTime().After(cutoff) {
				continue
			}
			if rerr := os.Remove(filepath.Join(bdir, ent.Name())); rerr == nil {
				removed++
			} else if !os.IsNotExist(rerr) {
				errs = append(errs, rerr)
			}
		}
	}
	return removed, errors.Join(errs...)
}
