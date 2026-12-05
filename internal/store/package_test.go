package store

import (
	"bytes"
	"testing"
)

func TestLatestReturnsIndexManifestForPackageAndScreenshotModules(t *testing.T) {
	t.Setenv("TIDED_HOME", t.TempDir())
	m := Module{
		Project:  "pkgproj",
		Name:     "bundle",
		Source:   "https://example.org/",
		Schedule: "1h",
		Shape:    "components",
		Capture:  "package",
		Tools:    []string{"screenshot"},
	}
	if err := Add(m); err != nil {
		t.Fatalf("Add: %v", err)
	}
	indexJSON := []byte(`{"schema":"tided.capture-package/v1"}`)
	fakePNG := []byte("\x89PNG\r\n\x1a\n\x00\x00\x00binary")
	changed, err := PutFiles(m.Project, m.Name, []File{
		{Path: Path, Content: indexJSON, MIMEType: "application/json"},
		{Path: "raw.html", Content: []byte("<html></html>"), MIMEType: "text/html"},
		{Path: "screenshot.png", Content: fakePNG, MIMEType: "image/png"},
	})
	if err != nil || !changed {
		t.Fatalf("PutFiles = (%v, %v)", changed, err)
	}

	got, mime, err := Latest(m.Project, m.Name)
	if err != nil {
		t.Fatalf("Latest: %v", err)
	}
	if mime != "application/json" || !bytes.Equal(got, indexJSON) {
		t.Fatalf("Latest should return index JSON without concatenating PNG; got mime=%q content=%q", mime, string(got))
	}

	shot, shotMIME, err := LatestPath(m.Project, m.Name, "screenshot.png")
	if err != nil || shotMIME != "image/png" || !bytes.Equal(shot, fakePNG) {
		t.Fatalf("LatestPath(screenshot.png) = (%d bytes, %q, %v)", len(shot), shotMIME, err)
	}
}

func TestAddRejectsIncompatibleModesAndNormalizesTools(t *testing.T) {
	t.Setenv("TIDED_HOME", t.TempDir())

	badCases := []Module{
		{Project: "p", Name: "pages-pkg", Source: "https://example.org/docs/", Schedule: "1h", Shape: "pages", Capture: "package"},
		{Project: "p", Name: "pages-shot", Source: "https://example.org/docs/", Schedule: "1h", Shape: "pages", Capture: "screenshot"},
		{Project: "p", Name: "pages-tool", Source: "https://example.org/docs/", Schedule: "1h", Shape: "pages", Tools: []string{"redirect_trace"}},
		{Project: "p", Name: "folder-drv", Source: t.TempDir(), Schedule: "10s", Shape: "folder", Driver: "chrome"},
		{Project: "p", Name: "news-cap", Source: "https://example.org/feed.xml", Schedule: "1h", Shape: "news", Capture: "package"},
	}
	for _, m := range badCases {
		if err := Add(m); err == nil {
			t.Fatalf("Add(%s) unexpectedly succeeded", m.Name)
		}
	}

	norm := Module{
		Project:  "p",
		Name:     "norm-tools",
		Source:   "https://example.org/norm",
		Schedule: "1h",
		Shape:    "components",
		Capture:  "package",
		Tools:    []string{"Screenshot", "redirect_trace", "screenshot"},
	}
	if err := Add(norm); err != nil {
		t.Fatalf("Add(norm-tools): %v", err)
	}
	stored, err := Get("p", "norm-tools")
	if err != nil {
		t.Fatalf("Get(norm-tools): %v", err)
	}
	if len(stored.Tools) != 2 || stored.Tools[0] != "redirect_trace" || stored.Tools[1] != "screenshot" {
		t.Fatalf("stored.Tools = %v, want [redirect_trace screenshot]", stored.Tools)
	}
}
