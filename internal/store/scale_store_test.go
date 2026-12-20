package store

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestSharedBlobPoolDeduplicationMerkleRootAndGC(t *testing.T) {
	t.Setenv("TIDED_HOME", t.TempDir())

	m1 := Module{Project: "scale", Name: "mod1", Source: "https://example.org/a", Schedule: "1h", Shape: "pages", KeepVersions: 2}
	m2 := Module{Project: "scale", Name: "mod2", Source: "https://example.org/b", Schedule: "1h", Shape: "pages", KeepVersions: 2}
	if err := Add(m1); err != nil {
		t.Fatal(err)
	}
	if err := Add(m2); err != nil {
		t.Fatal(err)
	}

	sharedBody := []byte("shared immutable section across versions and modules\n")
	for v := 1; v <= 4; v++ {
		_, err := PutFiles("scale", "mod1", []File{
			{Path: "shared.md", Content: sharedBody, MIMEType: "text/markdown"},
			{Path: "changing.md", Content: []byte(fmt.Sprintf("version-%d\n", v)), MIMEType: "text/markdown"},
		})
		if err != nil {
			t.Fatalf("PutFiles v%d: %v", v, err)
		}
		time.Sleep(2 * time.Millisecond)
	}
	// Sibling module storing the exact same sharedBody must reuse the single shared blob.
	if _, err := PutFiles("scale", "mod2", []File{
		{Path: "shared.md", Content: sharedBody, MIMEType: "text/markdown"},
	}); err != nil {
		t.Fatalf("PutFiles mod2: %v", err)
	}

	// Verify content_root_sha256 is persisted on state and latest reads work cleanly.
	st1 := GetState("scale", "mod1")
	if len(st1.ContentRootSHA256) != 64 {
		t.Fatalf("expected 64-char content_root_sha256, got %q", st1.ContentRootSHA256)
	}
	got, _, err := LatestPath("scale", "mod1", "shared.md")
	if err != nil || string(got) != string(sharedBody) {
		t.Fatalf("LatestPath shared.md = (%q, %v)", got, err)
	}

	// Because keep_versions=2, versions 1 and 2 were pruned, leaving their changing.md blobs orphaned.
	removed, err := GCBlobs(0)
	if err != nil {
		t.Fatalf("GCBlobs: %v", err)
	}
	if removed != 2 {
		t.Fatalf("GCBlobs removed %d unreferenced blobs, want 2", removed)
	}

	// Live blobs (shared.md + changing.md v3 & v4) must survive GC intact.
	gotAfterGC, _, err := LatestPath("scale", "mod1", "changing.md")
	if err != nil || string(gotAfterGC) != "version-4\n" {
		t.Fatalf("LatestPath after GC = (%q, %v)", gotAfterGC, err)
	}
	gotMod2, _, err := LatestPath("scale", "mod2", "shared.md")
	if err != nil || string(gotMod2) != string(sharedBody) {
		t.Fatalf("mod2 shared.md after GC = (%q, %v)", gotMod2, err)
	}
}

func TestReadBlobLegacyFallback(t *testing.T) {
	t.Setenv("TIDED_HOME", t.TempDir())
	legacyDir := t.TempDir()
	sha := "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	if err := os.MkdirAll(filepath.Join(legacyDir, "blobs"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(legacyDir, "blobs", sha), []byte("legacy-ok"), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := ReadBlob(legacyDir, sha)
	if err != nil || string(got) != "legacy-ok" {
		t.Fatalf("ReadBlob legacy fallback = (%q, %v), want legacy-ok", got, err)
	}
}

func TestShardPartitionsOriginsDisjointly(t *testing.T) {
	var mods []Module
	for i := 0; i < 40; i++ {
		mods = append(mods, Module{
			Project: "fleet",
			Name:    fmt.Sprintf("m-%d", i),
			Source:  fmt.Sprintf("https://host-%d.example.org/path-%d", i%10, i),
		})
	}
	seen := map[string]int{}
	originShard := map[string]int{}
	for idx := 1; idx <= 4; idx++ {
		sh, err := ParseShard(fmt.Sprintf("%d/4", idx))
		if err != nil {
			t.Fatalf("ParseShard(%d/4): %v", idx, err)
		}
		for _, m := range sh.Filter(mods) {
			seen[m.Name]++
			ok := OriginKey(m)
			if prev, exists := originShard[ok]; exists && prev != idx {
				t.Fatalf("origin %s split across shards %d and %d", ok, prev, idx)
			}
			originShard[ok] = idx
		}
	}
	if len(seen) != len(mods) {
		t.Fatalf("shards covered %d/%d modules", len(seen), len(mods))
	}
	for name, cnt := range seen {
		if cnt != 1 {
			t.Fatalf("module %s matched %d shards, want 1", name, cnt)
		}
	}
}
