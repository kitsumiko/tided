package fetch

import (
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/tided-io/tided/internal/store"
)

// MaxFolderFiles bounds a folder module; the manifest's max_pages replaces it at M2.
const MaxFolderFiles = 2000

var skipDirs = map[string]bool{".git": true, "node_modules": true, ".venv": true, "__pycache__": true, ".DS_Store": true}

var textExt = map[string]string{
	".md": "text/markdown", ".txt": "text/plain", ".go": "text/x-go", ".py": "text/x-python", ".sh": "text/x-shellscript",
	".toml": "application/toml", ".yaml": "application/yaml", ".yml": "application/yaml", ".json": "application/json",
	".html": "text/html", ".htm": "text/html", ".css": "text/css", ".js": "text/javascript", ".ts": "text/typescript",
	".rs": "text/x-rust", ".c": "text/x-c", ".h": "text/x-c", ".cc": "text/x-c++", ".cpp": "text/x-c++", ".java": "text/x-java",
	".rb": "text/x-ruby", ".swift": "text/x-swift", ".sql": "text/x-sql", ".xml": "application/xml", ".csv": "text/csv",
	".cfg": "text/plain", ".ini": "text/plain", ".env": "text/plain", "": "text/plain",
}

// Folder reads a directory into files, one per text file, paths relative to the directory with
// forward slashes. Binary files (by extension) and the usual tool directories are skipped.
func Folder(dir string) ([]store.File, error) {
	var out []store.File
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if p != dir && (skipDirs[d.Name()] || strings.HasPrefix(d.Name(), ".")) {
				return filepath.SkipDir
			}
			return nil
		}
		mime, ok := textExt[strings.ToLower(filepath.Ext(p))]
		if !ok {
			return nil
		}
		if len(out) >= MaxFolderFiles {
			return filepath.SkipAll
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(dir, p)
		out = append(out, store.File{Path: filepath.ToSlash(rel), Content: b, MIMEType: mime})
		return nil
	})
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out, err
}
