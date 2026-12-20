package fetch

import (
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/tided-io/tided/internal/store"
)

const (
	// MaxFolderFiles bounds the number of text files ingested by a folder module.
	MaxFolderFiles = 2000
	// MaxFolderFileBytes bounds any single file read from a folder module (2 MiB).
	MaxFolderFileBytes = 2 << 20
	// MaxFolderTotalBytes bounds total bytes ingested across one folder module snapshot (32 MiB).
	MaxFolderTotalBytes = 32 << 20
)

var skipDirs = map[string]bool{".git": true, "node_modules": true, ".venv": true, "__pycache__": true, ".DS_Store": true}

// textExt maps explicitly allowed source/documentation text file extensions to MIME types.
// Secret-bearing dotfiles (.env, .npmrc, .netrc) and extensionless files (e.g. id_rsa, credentials)
// are intentionally excluded fail-closed.
var textExt = map[string]string{
	".md": "text/markdown", ".txt": "text/plain", ".go": "text/x-go", ".py": "text/x-python", ".sh": "text/x-shellscript",
	".toml": "application/toml", ".yaml": "application/yaml", ".yml": "application/yaml", ".json": "application/json",
	".html": "text/html", ".htm": "text/html", ".css": "text/css", ".js": "text/javascript", ".ts": "text/typescript",
	".rs": "text/x-rust", ".c": "text/x-c", ".h": "text/x-c", ".cc": "text/x-c++", ".cpp": "text/x-c++", ".java": "text/x-java",
	".rb": "text/x-ruby", ".swift": "text/x-swift", ".sql": "text/x-sql", ".xml": "application/xml", ".csv": "text/csv",
	".cfg": "text/plain", ".ini": "text/plain",
}

// Folder reads a directory into files, one per regular non-hidden allowlisted text file, paths
// relative to the directory with forward slashes. Hidden files/directories, symlinks, binary files,
// secret dotfiles (.env), extensionless files, and oversized files are skipped fail-closed.
func Folder(dir string) ([]store.File, error) {
	return FolderWithLimits(dir, MaxFolderFiles, MaxFolderFileBytes, MaxFolderTotalBytes)
}

// FolderWithLimits reads a directory under explicit file-count, per-file, and total byte caps.
func FolderWithLimits(dir string, maxFiles, maxFileBytes, maxTotalBytes int) ([]store.File, error) {
	if maxFiles <= 0 {
		maxFiles = MaxFolderFiles
	}
	if maxFileBytes <= 0 {
		maxFileBytes = MaxFolderFileBytes
	}
	if maxTotalBytes <= 0 {
		maxTotalBytes = MaxFolderTotalBytes
	}
	var out []store.File
	totalBytes := 0
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		// Never follow symlinks (neither directory nor file symlinks).
		if d.Type()&os.ModeSymlink != 0 {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			if p != dir && (skipDirs[d.Name()] || strings.HasPrefix(d.Name(), ".")) {
				return filepath.SkipDir
			}
			return nil
		}
		// Skip hidden files (.env, .npmrc, .netrc, .DS_Store, etc.) and non-regular files.
		if strings.HasPrefix(d.Name(), ".") || !d.Type().IsRegular() {
			return nil
		}
		ext := strings.ToLower(filepath.Ext(p))
		if ext == "" {
			return nil
		}
		mime, ok := textExt[ext]
		if !ok {
			return nil
		}
		if len(out) >= maxFiles {
			return filepath.SkipAll
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		if info.Size() > int64(maxFileBytes) {
			return nil
		}
		if totalBytes+int(info.Size()) > maxTotalBytes {
			return filepath.SkipAll
		}
		f, err := os.Open(p)
		if err != nil {
			return err
		}
		b, readErr := io.ReadAll(io.LimitReader(f, int64(maxFileBytes)+1))
		_ = f.Close()
		if readErr != nil {
			return readErr
		}
		if len(b) > maxFileBytes {
			return nil
		}
		if totalBytes+len(b) > maxTotalBytes {
			return filepath.SkipAll
		}
		rel, err := filepath.Rel(dir, p)
		if err != nil {
			return fmt.Errorf("folder relative path %s: %w", p, err)
		}
		totalBytes += len(b)
		out = append(out, store.File{Path: filepath.ToSlash(rel), Content: b, MIMEType: mime})
		return nil
	})
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out, err
}
