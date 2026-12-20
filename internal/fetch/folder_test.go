package fetch

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestFolderSkipsSecretsSymlinksAndOversizedFiles(t *testing.T) {
	dir := t.TempDir()
	outside := t.TempDir()
	secretOutside := filepath.Join(outside, "id_rsa.txt")
	if err := os.WriteFile(secretOutside, []byte("PRIVATE KEY"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte("# Public Docs\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".env"), []byte("API_KEY=supersecret\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".hidden.md"), []byte("hidden secret\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "id_rsa"), []byte("extensionless key\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "huge.txt"), bytes.Repeat([]byte("A"), 2048), 0o644); err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" {
		if err := os.Symlink(secretOutside, filepath.Join(dir, "leak.txt")); err != nil {
			t.Fatal(err)
		}
	}

	files, err := FolderWithLimits(dir, 100, 1024, 4096)
	if err != nil {
		t.Fatalf("FolderWithLimits failed: %v", err)
	}
	if len(files) != 1 || files[0].Path != "README.md" {
		t.Fatalf("got files=%+v, want only README.md", files)
	}
}
