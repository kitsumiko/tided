package manifest

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/tided-io/tided/internal/store"
)

func TestNewsManifest(t *testing.T) {
	t.Setenv("TIDED_HOME", t.TempDir())
	path := filepath.Join(t.TempDir(), "tided.toml")
	base := "[project]\nname='test'\n[[module]]\nname='news'\nsource='https://example.invalid/feed'\nshape='%s'\nschedule='%s'\n[module.news]\nmax_items=2\nmax_retained_items=4\nmax_revisions=2\narticle_selector='#story'\n"
	if err := os.WriteFile(path, []byte(fmt.Sprintf(base, "news", "1h")), 0o644); err != nil {
		t.Fatal(err)
	}
	m, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := m.Apply(); err != nil {
		t.Fatal(err)
	}
	saved, err := store.Get("test", "news")
	if err != nil || saved.News == nil || saved.News.MaxItems != 2 || saved.News.ArticleSelector != "#story" {
		t.Fatal("news config did not persist", err)
	}
	for _, pair := range [][2]string{{"feed", "1h"}, {"news", "0s"}} {
		if err := os.WriteFile(path, []byte(fmt.Sprintf(base, pair[0], pair[1])), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := Load(path); err == nil {
			t.Fatal("invalid news manifest accepted")
		}
	}
	if err := os.WriteFile(path, []byte(fmt.Sprintf(base, "news", "1h")+"max_item=4\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(path); err == nil {
		t.Fatal("unknown news option silently ignored")
	}
}
