package manifest

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/tided-io/tided/internal/store"
)

func TestLinksManifest(t *testing.T) {
	t.Setenv("TIDED_HOME", t.TempDir())
	path := filepath.Join(t.TempDir(), "tided.toml")
	valid := "[project]\nname = \"idx\"\n[[module]]\nname = \"downloads\"\nsource = \"https://publisher.invalid/download/index.html\"\nshape = \"links\"\nschedule = \"24h\"\n"
	if err := os.WriteFile(path, []byte(valid), 0o644); err != nil {
		t.Fatal(err)
	}
	m, err := Load(path)
	if err != nil {
		t.Fatalf("load links manifest: %v", err)
	}
	if _, err := m.Apply(); err != nil {
		t.Fatalf("apply links manifest: %v", err)
	}
	saved, err := store.Get("idx", "downloads")
	if err != nil || saved.Shape != "links" {
		t.Fatalf("expected persisted links module, got %+v err=%v", saved, err)
	}

	badSource := "[project]\nname = \"idx\"\n[[module]]\nname = \"downloads\"\nsource = \"./local\"\nshape = \"links\"\n"
	if err := os.WriteFile(path, []byte(badSource), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(path); err == nil {
		t.Fatal("expected non-http(s) source for links shape to fail")
	}

	examplePath := filepath.Join("..", "..", "examples", "us-federal-tax", "tided.toml")
	em, err := Load(examplePath)
	if err != nil {
		t.Fatalf("example manifest failed validation: %v", err)
	}
	if len(em.Modules) != 8 {
		t.Fatalf("expected 8 modules in us-federal-tax example, got %d", len(em.Modules))
	}
}
