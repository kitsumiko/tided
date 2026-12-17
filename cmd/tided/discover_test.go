package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/tided-io/tided/internal/discover"
	"github.com/tided-io/tided/internal/manifest"
	"github.com/tided-io/tided/internal/search"
	"github.com/tided-io/tided/internal/store"
)

func TestDiscoverCLIFlagsModuleLookupEmitTOMLAndFeatures(t *testing.T) {
	t.Setenv("TIDED_HOME", t.TempDir())

	m := store.Module{
		Project:  "discproj",
		Name:     "legacy",
		Source:   "https://example.invalid/download/download.shtml",
		Schedule: "24h",
		Shape:    "links",
	}
	if err := store.Add(m); err != nil {
		t.Fatalf("store.Add: %v", err)
	}
	if _, err := store.Put(m.Project, m.Name, []byte("https://example.invalid/a.zip\tA\nhttps://example.invalid/b.zip\tB\n"), "text/plain"); err != nil {
		t.Fatalf("store.Put: %v", err)
	}

	orig := runDiscoverWorker
	t.Cleanup(func() { runDiscoverWorker = orig })

	var gotReq discover.Request
	runDiscoverWorker = func(_ context.Context, req discover.Request) (discover.Report, error) {
		gotReq = req
		return discover.Report{
			Schema:   discover.SchemaVersion,
			Mode:     req.Mode,
			SeedURLs: req.SeedURLs,
			Driver:   req.Driver,
			Robots:   discover.RobotsSummary{Origin: "https://example.invalid", Allowed: true, Sitemaps: []string{"https://example.invalid/sitemap.xml"}},
			Diagnosis: discover.Diagnosis{
				InitialStatus:    200,
				FinalURL:         req.SeedURLs[0],
				ContentType:      "text/html",
				ThinSPAShell:     true,
				VisibleTextBytes: 42,
				StaticLinkCount:  0,
			},
			Candidates: []discover.Candidate{{
				URL:              "https://example.invalid/rss/feed.xml",
				Kind:             "feed",
				RecommendedShape: "feed",
				DiscoveredVia:    "link_alternate",
			}},
			RelocationCandidates: []discover.RelocationCandidate{},
			APIHints:             []discover.APIHint{{URL: "https://example.invalid/api/v1/items.json", SourceURL: req.SeedURLs[0], DiscoveredVia: "static_script_literal"}},
			EscalationHints:      []string{"use_discovered_feed"},
			Nodes:                []discover.GraphNode{},
			Edges:                []discover.GraphEdge{},
			LimitsHit:            []string{},
		}, nil
	}

	// 1. Positional URL before flags works (-emit-toml) and produces valid manifest.
	var tomlBuf bytes.Buffer
	if err := runDiscoverCLITo([]string{"https://example.invalid/app", "-mode", "surface", "-emit-toml"}, &tomlBuf); err != nil {
		t.Fatalf("runDiscoverCLITo -emit-toml: %v", err)
	}
	if gotReq.Mode != discover.ModeSurface || len(gotReq.SeedURLs) != 1 || gotReq.SeedURLs[0] != "https://example.invalid/app" {
		t.Fatalf("unexpected request: %+v", gotReq)
	}
	tomlPath := filepath.Join(t.TempDir(), "tided.toml")
	if err := os.WriteFile(tomlPath, tomlBuf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := manifest.Load(tomlPath); err != nil {
		t.Fatalf("emitted TOML failed manifest.Load: %v\n%s", err, tomlBuf.String())
	}

	// 2. -project / -module passes BaselineLinks into Request and exports -features JSONL.
	var featBuf bytes.Buffer
	if err := runDiscoverCLITo([]string{"-project", "discproj", "-module", "legacy", "-mode", "relocate", "-features"}, &featBuf); err != nil {
		t.Fatalf("runDiscoverCLITo -module -features: %v", err)
	}
	if gotReq.BaselineLinks != 2 || gotReq.Mode != discover.ModeRelocate {
		t.Fatalf("expected BaselineLinks=2 and mode=relocate, got %+v", gotReq)
	}
	if !strings.Contains(featBuf.String(), `"thin_spa_shell":"true"`) || !strings.Contains(featBuf.String(), `"feed_count":"1"`) {
		t.Fatalf("unexpected -features JSONL: %s", featBuf.String())
	}
}

func TestCompiledDiscoverWorkerRejectsInvalidRequest(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "tided")
	if runtime.GOOS == "windows" {
		bin += ".exe"
	}
	build := exec.Command("go", "build", "-o", bin, ".")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build cmd/tided: %v\n%s", err, out)
	}

	// Valid JSON with invalid mode returns clean JSON error inside discover.Report.
	in, _ := json.Marshal(discover.Request{Mode: "invalid", SeedURLs: []string{"https://example.invalid"}})
	cmd := exec.Command(bin, "discover-worker")
	cmd.Stdin = bytes.NewReader(in)
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("discover-worker exited non-zero on handled validation error: %v", err)
	}
	var rep discover.Report
	if err := json.Unmarshal(out, &rep); err != nil {
		t.Fatalf("decode discover-worker output %q: %v", string(out), err)
	}
	if rep.Error == "" || !strings.Contains(rep.Error, "mode") {
		t.Fatalf("expected handled mode error in report, got %+v", rep)
	}
}

func TestDiscoverCLISearchQueryWiringAndFailClosed(t *testing.T) {
	// Fail-closed flag combinations.
	for _, bad := range [][]string{
		{"-query", "us code"},
		{"-search", "brave"},
		{"-search-only"},
	} {
		var buf bytes.Buffer
		if err := runDiscoverCLITo(bad, &buf); err == nil {
			t.Fatalf("runDiscoverCLITo(%v) expected error, got nil", bad)
		}
	}

	origSearch := runSearch
	origWorker := runDiscoverWorker
	t.Cleanup(func() {
		runSearch = origSearch
		runDiscoverWorker = origWorker
	})

	var gotSearchReq search.Request
	runSearch = func(_ context.Context, req search.Request) (search.Response, error) {
		gotSearchReq = req
		return search.Response{
			Schema:      search.SchemaVersion,
			Provider:    search.ProviderBrave,
			Query:       req.Query,
			FilteredOut: 1,
			Results: []search.Result{
				{URL: "https://uscode.house.gov/download.html", Title: "House OLRC"},
				{URL: "https://www.govinfo.gov/app/collection/USCODE", Title: "GovInfo"},
			},
		}, nil
	}

	var gotDiscoverReq discover.Request
	runDiscoverWorker = func(_ context.Context, req discover.Request) (discover.Report, error) {
		gotDiscoverReq = req
		return discover.Report{
			Schema:   discover.SchemaVersion,
			Mode:     req.Mode,
			SeedURLs: req.SeedURLs,
			Driver:   req.Driver,
			Robots:   discover.RobotsSummary{Origin: "https://uscode.house.gov", Allowed: true, Sitemaps: []string{}},
			Candidates: []discover.Candidate{
				{URL: "https://www.govinfo.gov/rss/uscode.xml", Kind: "feed", RecommendedShape: "feed", DiscoveredVia: "conventional_feed_probe"},
			},
			RelocationCandidates: []discover.RelocationCandidate{},
			APIHints:             []discover.APIHint{},
			EscalationHints:      []string{},
			Nodes:                []discover.GraphNode{},
			Edges:                []discover.GraphEdge{},
			LimitsHit:            []string{},
		}, nil
	}

	// 1. -search-only returns canonical tided.search/v1 JSON without invoking discover-worker.
	var searchOnlyBuf bytes.Buffer
	if err := runDiscoverCLITo([]string{"-query", "us code title 26", "-search", "brave", "-search-limit", "3", "-search-only"}, &searchOnlyBuf); err != nil {
		t.Fatalf("runDiscoverCLITo -search-only: %v", err)
	}
	if gotSearchReq.Provider != "brave" || gotSearchReq.Limit != 3 || len(gotDiscoverReq.SeedURLs) != 0 {
		t.Fatalf("unexpected -search-only behavior searchReq=%+v discoverReq=%+v", gotSearchReq, gotDiscoverReq)
	}
	if !strings.Contains(searchOnlyBuf.String(), `"schema": "tided.search/v1"`) {
		t.Fatalf("expected tided.search/v1 output, got: %s", searchOnlyBuf.String())
	}

	// 2. Full -query -> discover -> JSON report attaches Search provenance and passes all seeds.
	var repBuf bytes.Buffer
	if err := runDiscoverCLITo([]string{"-query", "us code title 26", "-search", "brave"}, &repBuf); err != nil {
		t.Fatalf("runDiscoverCLITo -query: %v", err)
	}
	if len(gotDiscoverReq.SeedURLs) != 2 {
		t.Fatalf("expected 2 seed URLs from search, got %v", gotDiscoverReq.SeedURLs)
	}
	var rep discover.Report
	if err := json.Unmarshal(repBuf.Bytes(), &rep); err != nil {
		t.Fatalf("decode report: %v", err)
	}
	if rep.Search == nil || rep.Search.Provider != "brave" || rep.Search.CandidatesFound != 3 || rep.Search.FilteredOut != 1 || len(rep.Search.SeedsSelected) != 2 {
		t.Fatalf("unexpected Search provenance: %+v", rep.Search)
	}

	// 3. -emit-toml derives project name cleanly from query and validates with manifest.Load.
	var tomlBuf bytes.Buffer
	if err := runDiscoverCLITo([]string{"-query", "US Code Title 26", "-search", "brave", "-emit-toml"}, &tomlBuf); err != nil {
		t.Fatalf("runDiscoverCLITo -query -emit-toml: %v", err)
	}
	if !strings.Contains(tomlBuf.String(), `name = "us-code-title-26"`) {
		t.Fatalf("expected project slug derived from query, got:\n%s", tomlBuf.String())
	}
	tomlPath := filepath.Join(t.TempDir(), "tided.toml")
	if err := os.WriteFile(tomlPath, tomlBuf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := manifest.Load(tomlPath); err != nil {
		t.Fatalf("emitted TOML failed manifest.Load: %v", err)
	}
}
