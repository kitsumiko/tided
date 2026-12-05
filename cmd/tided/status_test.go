package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/tided-io/tided/internal/envelope"
	"github.com/tided-io/tided/internal/fetch"
	"github.com/tided-io/tided/internal/manifest"
	"github.com/tided-io/tided/internal/store"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestStatusJSONStructureDeterminismAndSHA256Parity(t *testing.T) {
	t.Setenv("TIDED_HOME", t.TempDir())

	// Empty store emits a valid empty JSON array, never null.
	emptyOut, err := formatStatusJSON("")
	if err != nil {
		t.Fatalf("empty status json: %v", err)
	}
	if strings.TrimSpace(string(emptyOut)) != "[]" {
		t.Fatalf("expected empty JSON array, got %q", string(emptyOut))
	}

	mod := store.Module{
		Project:  "federal-index",
		Name:     "release-downloads",
		Source:   "https://publisher.invalid/download/index.html",
		Schedule: "24h",
		Shape:    "links",
	}
	if err := store.Add(mod); err != nil {
		t.Fatal(err)
	}

	// Before first fetch: versions=0, stale=true, empty content_sha256, bytes=0, errors=[].
	preJSON, err := formatStatusJSON("federal-index")
	if err != nil {
		t.Fatal(err)
	}
	var pre []StatusEntry
	if err := json.Unmarshal(preJSON, &pre); err != nil {
		t.Fatalf("unmarshal pre: %v", err)
	}
	if len(pre) != 1 || pre[0].Versions != 0 || !pre[0].Stale || pre[0].ContentSHA256 != "" || pre[0].Bytes != 0 || len(pre[0].Errors) != 0 {
		t.Fatalf("unexpected pre-fetch status: %+v", pre)
	}

	// Verify required keys are always present in JSON output (no omitted fields).
	var rawMaps []map[string]any
	if err := json.Unmarshal(preJSON, &rawMaps); err != nil {
		t.Fatal(err)
	}
	requiredKeys := []string{
		"project", "name", "source", "uri", "shape", "schedule",
		"versions", "fresh_as_of", "changed_since", "stale",
		"last_attempt", "next_attempt", "content_sha256", "bytes", "errors",
	}
	for _, k := range requiredKeys {
		if _, ok := rawMaps[0][k]; !ok {
			t.Fatalf("missing required JSON key %q in:\n%s", k, string(preJSON))
		}
	}

	// Store v1 content and verify exact SHA-256 & byte-length parity with store.Latest.
	v1 := []byte("https://publisher.invalid/download/usc26@118-274.zip\tTitle 26 XML (118-274)\n")
	if changed, err := store.Put(mod.Project, mod.Name, v1, "text/plain"); err != nil || !changed {
		t.Fatalf("put v1: changed=%v err=%v", changed, err)
	}

	out1, err := formatStatusJSON("federal-index")
	if err != nil {
		t.Fatal(err)
	}
	out2, err := formatStatusJSON("federal-index")
	if err != nil {
		t.Fatal(err)
	}
	if string(out1) != string(out2) {
		t.Fatalf("status -json is not deterministic:\n%s\nvs\n%s", string(out1), string(out2))
	}

	var entries1 []StatusEntry
	if err := json.Unmarshal(out1, &entries1); err != nil {
		t.Fatal(err)
	}
	got := entries1[0]
	latest, _, err := store.Latest(mod.Project, mod.Name)
	if err != nil {
		t.Fatal(err)
	}
	sum1 := sha256.Sum256(latest)
	wantSHA1 := hex.EncodeToString(sum1[:])

	if got.Name != "release-downloads" || got.URI != "tided://federal-index/release-downloads/index" || got.Shape != "links" {
		t.Fatalf("unexpected identity fields: %+v", got)
	}
	if got.Versions != 1 || got.Stale || got.FreshAsOf == "" || got.ChangedSince != "" {
		t.Fatalf("unexpected v1 freshness fields: %+v", got)
	}
	if got.ContentSHA256 != wantSHA1 || got.Bytes != len(latest) {
		t.Fatalf("v1 digest/size mismatch: got sha=%s bytes=%d, want sha=%s bytes=%d", got.ContentSHA256, got.Bytes, wantSHA1, len(latest))
	}

	// Identical content leaves versions=1, changed_since="", and content_sha256 unchanged.
	if changed, err := store.Put(mod.Project, mod.Name, v1, "text/plain"); err != nil || changed {
		t.Fatalf("put identical v1: changed=%v err=%v", changed, err)
	}
	sameOut, err := formatStatusJSON("federal-index")
	if err != nil {
		t.Fatal(err)
	}
	var sameEntries []StatusEntry
	if err := json.Unmarshal(sameOut, &sameEntries); err != nil {
		t.Fatal(err)
	}
	if sameEntries[0].Versions != 1 || sameEntries[0].ChangedSince != "" || sameEntries[0].ContentSHA256 != wantSHA1 {
		t.Fatalf("identical put mutated version metadata: %+v", sameEntries[0])
	}

	// New content bumps versions=2, sets changed_since, and updates content_sha256.
	v2 := append(append([]byte{}, v1...), []byte("https://publisher.invalid/download/usc26@119-120.zip\tTitle 26 XML (119-120)\n")...)
	if changed, err := store.Put(mod.Project, mod.Name, v2, "text/plain"); err != nil || !changed {
		t.Fatalf("put v2: changed=%v err=%v", changed, err)
	}
	v2Out, err := formatStatusJSON("federal-index")
	if err != nil {
		t.Fatal(err)
	}
	var v2Entries []StatusEntry
	if err := json.Unmarshal(v2Out, &v2Entries); err != nil {
		t.Fatal(err)
	}
	sum2 := sha256.Sum256(v2)
	wantSHA2 := hex.EncodeToString(sum2[:])
	if v2Entries[0].Versions != 2 || v2Entries[0].ChangedSince == "" || v2Entries[0].ContentSHA256 != wantSHA2 || v2Entries[0].Bytes != len(v2) {
		t.Fatalf("unexpected v2 status: %+v", v2Entries[0])
	}

	// Recorded error preserves versions=2, fresh_as_of, and content_sha256 while surfacing errors.
	store.RecordAttempt(mod.Project, mod.Name, errors.New("status 503"))
	errOut, err := formatStatusJSON("federal-index")
	if err != nil {
		t.Fatal(err)
	}
	var errEntries []StatusEntry
	if err := json.Unmarshal(errOut, &errEntries); err != nil {
		t.Fatal(err)
	}
	if errEntries[0].Versions != 2 || errEntries[0].ContentSHA256 != wantSHA2 || errEntries[0].FreshAsOf != v2Entries[0].FreshAsOf {
		t.Fatalf("error attempt altered preserved snapshot: %+v", errEntries[0])
	}
	if len(errEntries[0].Errors) != 1 || !strings.Contains(errEntries[0].Errors[0], "status 503") {
		t.Fatalf("expected recorded 503 error, got %+v", errEntries[0].Errors)
	}
}

func TestStatusJSONMultiFileFolderParity(t *testing.T) {
	t.Setenv("TIDED_HOME", t.TempDir())
	mod := store.Module{
		Project:  "docs-proj",
		Name:     "notes",
		Source:   "/tmp/notes",
		Schedule: "10s",
		Shape:    "folder",
	}
	if err := store.Add(mod); err != nil {
		t.Fatal(err)
	}
	files := []store.File{
		{Path: "a.md", Content: []byte("alpha\n"), MIMEType: "text/markdown"},
		{Path: "b.md", Content: []byte("beta\n"), MIMEType: "text/markdown"},
	}
	if _, err := store.PutFiles(mod.Project, mod.Name, files); err != nil {
		t.Fatal(err)
	}
	latest, _, err := store.Latest(mod.Project, mod.Name)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(latest)
	wantSHA := hex.EncodeToString(sum[:])

	out, err := formatStatusJSON("docs-proj")
	if err != nil {
		t.Fatal(err)
	}
	var entries []StatusEntry
	if err := json.Unmarshal(out, &entries); err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].ContentSHA256 != wantSHA || entries[0].Bytes != len(latest) {
		t.Fatalf("folder parity mismatch: got %+v want sha=%s bytes=%d", entries, wantSHA, len(latest))
	}
}

func TestFetchDueEndToEndLinksBudgetRobotsAndErrorPreservation(t *testing.T) {
	t.Setenv("TIDED_HOME", t.TempDir())

	statusCode := http.StatusOK
	robotsTxt := "User-agent: *\nAllow: /\n"
	htmlBody := `<html><body><div class="banner">v1</div><a href="releasepoints/us/pl/118/274/xml_usc26@118-274.zip">Title 26 (118-274)</a></body></html>`

	now := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	mkClient := func() *fetch.Client {
		c := fetch.NewClient()
		c.MinInterval = time.Millisecond
		c.RobotsTTL = time.Nanosecond // re-evaluate robots.txt on every test step
		c.Now = func() time.Time { return now }
		c.Sleep = func(_ context.Context, d time.Duration) error {
			now = now.Add(d)
			return nil
		}
		c.HTTPClient = &http.Client{
			Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
				h := make(http.Header)
				if r.URL.Path == "/robots.txt" {
					h.Set("Content-Type", "text/plain")
					return &http.Response{StatusCode: http.StatusOK, Header: h, Body: io.NopCloser(strings.NewReader(robotsTxt))}, nil
				}
				h.Set("Content-Type", "text/html; charset=utf-8")
				return &http.Response{StatusCode: statusCode, Header: h, Body: io.NopCloser(strings.NewReader(htmlBody))}, nil
			}),
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		}
		return c
	}

	client := mkClient()
	origWorker := runFetchWorker
	runFetchWorker = func(ctx context.Context, req fetch.WorkerRequest) (fetch.WorkerResponse, error) {
		resp := fetch.ExecuteWorkerWithClient(ctx, client, req)
		if resp.Error != "" {
			return resp, errors.New(resp.Error)
		}
		return resp, nil
	}
	t.Cleanup(func() { runFetchWorker = origWorker })

	projDir := t.TempDir()
	tomlPath := filepath.Join(projDir, "tided.toml")
	manifestText := `[project]
name = "statutory-e2e"

[[module]]
name = "downloads"
source = "https://publisher.invalid/download/index.html"
shape = "links"
schedule = "24h"

[budget]
bytes_per_fetch = "2KB"
bytes_per_read = "64KB"
tokens_per_read = 8000
tokens_per_day = 400000
`
	if err := os.WriteFile(tomlPath, []byte(manifestText), 0o644); err != nil {
		t.Fatal(err)
	}
	m, err := manifest.Load(tomlPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := m.Apply(); err != nil {
		t.Fatal(err)
	}

	getEntry := func() StatusEntry {
		t.Helper()
		b, err := formatStatusJSON("statutory-e2e")
		if err != nil {
			t.Fatal(err)
		}
		var list []StatusEntry
		if err := json.Unmarshal(b, &list); err != nil {
			t.Fatal(err)
		}
		if len(list) != 1 {
			t.Fatalf("expected 1 module, got %d", len(list))
		}
		return list[0]
	}

	// 1. Baseline sync.
	if err := fetchDue("statutory-e2e", false); err != nil {
		t.Fatalf("baseline fetchDue: %v", err)
	}
	s1 := getEntry()
	if s1.Versions != 1 || s1.Stale || s1.ChangedSince != "" || len(s1.Errors) != 0 {
		t.Fatalf("unexpected v1 status: %+v", s1)
	}
	mod, err := store.Get("statutory-e2e", "downloads")
	if err != nil {
		t.Fatal(err)
	}
	raw1, _, err := store.Latest("statutory-e2e", "downloads")
	if err != nil {
		t.Fatal(err)
	}
	env1 := envelope.Read(s1.URI, mod, raw1, 0, 0, "test")
	if !strings.Contains(env1.Content, "https://publisher.invalid/download/releasepoints/us/pl/118/274/xml_usc26@118-274.zip\tTitle 26 (118-274)\n") {
		t.Fatalf("expected resolved zip URL in envelope, got %q", env1.Content)
	}

	// 2. Chrome-only HTML edit -> versions stays 1 and content_sha256 unchanged.
	htmlBody = `<html><body><header>Updated maintenance notice 2026-12-01</header><a href="releasepoints/us/pl/118/274/xml_usc26@118-274.zip#top">  Title 26 (118-274) </a><footer>v2</footer></body></html>`
	if err := fetchDue("statutory-e2e", true); err != nil {
		t.Fatalf("chrome fetchDue: %v", err)
	}
	sChrome := getEntry()
	if sChrome.Versions != 1 || sChrome.ContentSHA256 != s1.ContentSHA256 || sChrome.ChangedSince != "" {
		t.Fatalf("chrome-only edit caused churn: %+v vs %+v", sChrome, s1)
	}

	// 3. New .zip release link -> versions=2, changed_since set, new content_sha256.
	htmlBody = `<html><body><a href="releasepoints/us/pl/118/274/xml_usc26@118-274.zip">Title 26 (118-274)</a><a href="releasepoints/us/pl/119/120/xml_usc26@119-120.zip">Title 26 (119-120)</a></body></html>`
	if err := fetchDue("statutory-e2e", true); err != nil {
		t.Fatalf("v2 fetchDue: %v", err)
	}
	s2 := getEntry()
	if s2.Versions != 2 || s2.ContentSHA256 == s1.ContentSHA256 || s2.ChangedSince == "" {
		t.Fatalf("new release did not advance version/digest: %+v", s2)
	}

	// 4. HTTP 503 preserves last-good snapshot and records error.
	statusCode = http.StatusServiceUnavailable
	if err := fetchDue("statutory-e2e", true); err == nil {
		t.Fatal("expected HTTP 503 fetchDue to fail")
	}
	s503 := getEntry()
	if s503.Versions != 2 || s503.ContentSHA256 != s2.ContentSHA256 || s503.FreshAsOf != s2.FreshAsOf || len(s503.Errors) == 0 {
		t.Fatalf("HTTP 503 did not preserve snapshot or record error: %+v", s503)
	}

	// 5. Oversized body (> 2KB bytes_per_fetch) fails closed and preserves snapshot.
	statusCode = http.StatusOK
	htmlBody = "<html><body>" + strings.Repeat("x", 4096) + "</body></html>"
	if err := fetchDue("statutory-e2e", true); err == nil || !strings.Contains(err.Error(), "bytes_per_fetch") {
		t.Fatalf("expected bytes_per_fetch error, got %v", err)
	}
	sOver := getEntry()
	if sOver.Versions != 2 || sOver.ContentSHA256 != s2.ContentSHA256 {
		t.Fatalf("oversized fetch mutated snapshot: %+v", sOver)
	}

	// 6. robots.txt disallow fails closed and preserves snapshot.
	now = now.Add(time.Second)
	htmlBody = `<html><body><a href="new.zip">New</a></body></html>`
	robotsTxt = "User-agent: *\nDisallow: /download/\n"
	if err := fetchDue("statutory-e2e", true); err == nil || !strings.Contains(err.Error(), "robots.txt") {
		t.Fatalf("expected robots.txt error, got %v", err)
	}
	sRob := getEntry()
	if sRob.Versions != 2 || sRob.ContentSHA256 != s2.ContentSHA256 {
		t.Fatalf("robots disallow mutated snapshot: %+v", sRob)
	}
}
