package manifest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tided-io/tided/internal/store"
)

func TestLoadAndApplyCrawlerCoreModes(t *testing.T) {
	t.Setenv("TIDED_HOME", t.TempDir())
	dir := t.TempDir()
	p := filepath.Join(dir, FileName)
	content := `[project]
name = "core-modes"

[[module]]
name = "fares-pkg"
source = "https://fares.example.org/routes"
schedule = "15m"
shape = "components"
parsers = ["text", "tables", "media"]
driver = "playwright"
render_wait = "2500ms"
capture = "package"
tools = ["screenshot", "redirect_trace"]

[[module]]
name = "shot-only"
source = "https://interiors.example.org/cover"
schedule = "6h"
capture = "screenshot"
render_wait = "1500ms"
`
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	m, err := Load(p)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if _, err := m.Apply(); err != nil {
		t.Fatalf("Apply: %v", err)
	}
	got, err := store.Get("core-modes", "fares-pkg")
	if err != nil {
		t.Fatalf("store.Get: %v", err)
	}
	if got.Driver != "playwright" || got.RenderWait != "2500ms" || got.Capture != "package" || len(got.Tools) != 2 || got.Tools[0] != "redirect_trace" || got.Tools[1] != "screenshot" {
		t.Fatalf("unexpected stored module: %+v", got)
	}
}

func TestManifestRejectsInvalidCoreModes(t *testing.T) {
	cases := []struct {
		name string
		toml string
		want string
	}{
		{
			name: "unsafe driver path traversal",
			toml: "[project]\nname=\"bad\"\n[[module]]\nname=\"m\"\nsource=\"https://example.org/\"\ndriver=\"../evil\"\n",
			want: "driver",
		},
		{
			name: "render_wait above 60s cap",
			toml: "[project]\nname=\"bad\"\n[[module]]\nname=\"m\"\nsource=\"https://example.org/\"\nrender_wait=\"90s\"\n",
			want: "exceeds maximum",
		},
		{
			name: "unknown capture mode",
			toml: "[project]\nname=\"bad\"\n[[module]]\nname=\"m\"\nsource=\"https://example.org/\"\ncapture=\"archive\"\n",
			want: "capture",
		},
		{
			name: "unknown tool",
			toml: "[project]\nname=\"bad\"\n[[module]]\nname=\"m\"\nsource=\"https://example.org/\"\ntools=[\"magic\"]\n",
			want: "unknown tool",
		},
		{
			name: "package capture disallowed on shape=pages",
			toml: "[project]\nname=\"bad\"\n[[module]]\nname=\"m\"\nsource=\"https://example.org/\"\nshape=\"pages\"\ncapture=\"package\"\n",
			want: "shape=pages",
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

func TestCrawlerCoreTemplateManifestLoadsCleanly(t *testing.T) {
	p := filepath.Join("..", "..", "examples", "crawler-core-template", FileName)
	m, err := Load(p)
	if err != nil {
		t.Fatalf("Load(%s): %v", p, err)
	}
	if m.Project.Name != "crawler-core-template" || len(m.Modules) != 5 {
		t.Fatalf("unexpected template manifest: project=%q modules=%d", m.Project.Name, len(m.Modules))
	}
}
