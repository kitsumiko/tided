package store

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestNewsSnapshotStorage(t *testing.T) {
	t.Setenv("TIDED_HOME", t.TempDir())
	m := Module{Project: "test", Name: "news", Source: "https://example.invalid/feed", Schedule: "1h", Shape: "news"}
	if err := Add(m); err != nil {
		t.Fatal(err)
	}
	unlock, err := LockModule(m.Project, m.Name)
	if err != nil {
		t.Fatal(err)
	}
	if other, err := LockModule(m.Project, m.Name); err == nil {
		other()
		t.Fatal("concurrent writer accepted")
	}
	unlock()
	files := []File{{Path: "index", Content: []byte(`{"items":[]}`), MIMEType: "application/json"}, {Path: "captures/raw", Content: []byte("evidence"), MIMEType: "text/plain"}}
	if changed, err := PutFiles(m.Project, m.Name, files); err != nil || !changed {
		t.Fatal(changed, err)
	}
	a := GetState(m.Project, m.Name)
	if _, err := Files(m.Project, m.Name, 4); err == nil {
		t.Fatal("byte limit ignored")
	}
	if got, _, err := Latest(m.Project, m.Name); err != nil || string(got) != string(files[0].Content) {
		t.Fatal("news default joined evidence", err)
	}
	if err := os.MkdirAll(filepath.Join(moduleDir(m.Project, m.Name), "versions", ".pending-unfinished"), 0o755); err != nil {
		t.Fatal(err)
	}
	if got, err := Files(m.Project, m.Name, 1024); err != nil || len(got) != 2 {
		t.Fatal("pending version became visible", err)
	}
	if changed, err := PutFiles(m.Project, m.Name, files); err != nil || changed {
		t.Fatal("same content changed", err)
	}
	if b := GetState(m.Project, m.Name); b.Versions != a.Versions || !b.FreshAsOf.After(a.FreshAsOf) {
		t.Fatal("freshness/version mismatch")
	}
	for _, text := range []string{"second", "third"} {
		files[0].Content = []byte(text)
		if _, err := PutFiles(m.Project, m.Name, files); err != nil {
			t.Fatal(err)
		}
	}
	if err := PruneNews(m.Project, m.Name); err != nil {
		t.Fatal(err)
	}
	dirs, _ := os.ReadDir(filepath.Join(moduleDir(m.Project, m.Name), "versions"))
	count := 0
	for _, d := range dirs {
		if !strings.HasPrefix(d.Name(), ".") {
			count++
		}
	}
	if count != 2 {
		t.Fatal("unbounded snapshots", count)
	}
	idx, _ := latestIndex(m.Project, m.Name)
	bp, err := BlobPath(idx.Paths["index"].SHA256)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(bp, []byte("corruption"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Files(m.Project, m.Name, 1024); err == nil {
		t.Fatal("corruption ignored")
	}
}

func TestNewsFailureState(t *testing.T) {
	t.Setenv("TIDED_HOME", t.TempDir())
	m := Module{Project: "test", Name: "news", Shape: "news", Schedule: "1h"}
	if _, err := Put(m.Project, m.Name, []byte("old"), "text/plain"); err != nil {
		t.Fatal(err)
	}
	prior := GetState(m.Project, m.Name)
	next := time.Now().Add(time.Hour)
	if err := RecordDeferredAttempt(m.Project, m.Name, os.ErrPermission, next); err != nil {
		t.Fatal(err)
	}
	s := GetState(m.Project, m.Name)
	if !s.LastSuccess.Equal(prior.LastSuccess) || !s.NextAttempt.Equal(next) || !Stale(m, s) || len(s.Errors) != 1 {
		t.Fatalf("failure state: %+v", s)
	}
	if _, err := Put(m.Project, m.Name, []byte("new"), "text/plain"); err != nil {
		t.Fatal(err)
	}
	s = GetState(m.Project, m.Name)
	if len(s.Errors) != 0 || !s.NextAttempt.IsZero() {
		t.Fatal("successful retry did not clear failure")
	}
}
