package manifest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tided-io/tided/internal/store"
)

func TestLoadAndApplyComponentsShape(t *testing.T) {
	t.Setenv("TIDED_HOME", t.TempDir())
	dir := t.TempDir()
	tomlPath := filepath.Join(dir, FileName)
	content := `[project]
name = "parser-demo"

[[module]]
name = "fares"
source = "https://fares.example.org/routes"
schedule = "1h"
shape = "components"
parsers = ["text", "tables", "media"]

[[module]]
name = "full"
source = "https://docs.example.org/api"
schedule = "1h"
shape = "components"
`
	if err := os.WriteFile(tomlPath, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	m, err := Load(tomlPath)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	mods, err := m.Apply()
	if err != nil {
		t.Fatalf("Apply: %v", err)
	}
	if len(mods) != 2 {
		t.Fatalf("applied modules = %d, want 2", len(mods))
	}
	got, err := store.Get("parser-demo", "fares")
	if err != nil {
		t.Fatalf("store.Get: %v", err)
	}
	if got.Shape != "components" || len(got.Parsers) != 3 || got.Parsers[1] != "tables" {
		t.Fatalf("stored module = %+v", got)
	}
}

func TestManifestRejectsInvalidParsersOption(t *testing.T) {
	cases := []struct {
		name string
		toml string
		want string
	}{
		{
			name: "parsers on non-components shape",
			toml: "[project]\nname = \"bad\"\n[[module]]\nname = \"m\"\nsource = \"https://example.org/\"\nshape = \"page\"\nparsers = [\"text\"]\n",
			want: "requires shape=components",
		},
		{
			name: "unknown parser module name",
			toml: "[project]\nname = \"bad\"\n[[module]]\nname = \"m\"\nsource = \"https://example.org/\"\nshape = \"components\"\nparsers = [\"text\", \"bogus\"]\n",
			want: "unknown parser module",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := filepath.Join(t.TempDir(), FileName)
			if err := os.WriteFile(p, []byte(tc.toml), 0o644); err != nil {
				t.Fatal(err)
			}
			_, err := Load(p)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("Load err = %v, want substring %q", err, tc.want)
			}
		})
	}
}
