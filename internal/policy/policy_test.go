package policy

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/tided-io/tided/internal/fetch"
	"github.com/tided-io/tided/internal/pagecomp"
	"github.com/tided-io/tided/internal/store"
)

func TestExtractModuleHonestMissingnessAndProjection(t *testing.T) {
	home := t.TempDir()
	t.Setenv("TIDED_HOME", home)

	// 1. Rich package capture with redirect_trace enabled and all parser lenses on.
	richHTML := []byte(`<!doctype html><html><body>
		<main>
			<h1>Status Board</h1>
			<p>Service healthy</p>
			<a href="/changelog">Changelog</a>
			<table><thead><tr><th>Region</th><th>State</th></tr></thead><tbody><tr><td>US</td><td>OK</td></tr></tbody></table>
			<figure><img src="/img/ok.png" alt="OK"><figcaption>Healthy</figcaption></figure>
			<iframe src="/embed/chart"></iframe>
			<input type="text" name="q">
			<script>fetch("https://api.example.org/status");</script>
		</main>
	</body></html>`)

	trace := &fetch.RedirectTrace{
		Schema:     fetch.RedirectTraceSchema,
		InitialURL: "https://example.org/start",
		FinalURL:   "https://example.org/status",
		HopCount:   2,
		Complete:   true,
		Hops: []fetch.RedirectHop{
			{Hop: 1, URL: "https://example.org/start", Status: 302, Mechanism: "http_redirect"},
			{Hop: 2, URL: "https://example.org/status", Status: 200, Mechanism: "final_response"},
		},
		MetaRefreshTargets:   []fetch.MetaRefresh{},
		JSRedirectIndicators: []string{},
	}
	pkgFiles, err := fetch.BuildCapturePackage(context.Background(), fetch.PackageBuildInput{
		RawBody:     richHTML,
		ContentType: "text/html",
		FinalURL:    "https://example.org/status",
		HTTPStatus:  200,
		Driver:      "http",
		Tools:       []string{"redirect_trace"},
		Trace:       trace,
	})
	if err != nil {
		t.Fatalf("BuildCapturePackage: %v", err)
	}
	mPkg := store.Module{
		Project:  "demo",
		Name:     "rich-pkg",
		Source:   "https://example.org/start",
		Schedule: "1h",
		Shape:    "components",
		Capture:  "package",
		Tools:    []string{"redirect_trace"},
	}
	if err := store.Add(mPkg); err != nil {
		t.Fatalf("store.Add rich-pkg: %v", err)
	}
	var storeFiles []store.File
	for _, wf := range pkgFiles {
		storeFiles = append(storeFiles, store.File{Path: wf.Path, Content: wf.Content, MIMEType: wf.MIMEType})
	}
	if _, err := store.PutFiles(mPkg.Project, mPkg.Name, storeFiles); err != nil {
		t.Fatalf("store.PutFiles rich-pkg: %v", err)
	}

	// 2. Filtered-lens components module (parsers=["text", "tables"] -> scripts/controls/frames/links/media not_requested).
	sel, err := pagecomp.ParseModuleSelection([]string{"text", "tables"})
	if err != nil {
		t.Fatalf("ParseModuleSelection: %v", err)
	}
	opts := pagecomp.DefaultOptions()
	opts.Modules = &sel
	opts.StaticScriptSyntax = false
	filteredDoc, err := pagecomp.Extract(context.Background(), pagecomp.Input{
		Body:           richHTML,
		DocumentURL:    "https://example.org/filtered",
		ContentType:    "text/html",
		Representation: pagecomp.RepHTTPHTML,
	}, opts)
	if err != nil {
		t.Fatalf("pagecomp.Extract filtered: %v", err)
	}
	filteredBytes, err := filteredDoc.MarshalCanonical()
	if err != nil {
		t.Fatalf("MarshalCanonical filtered: %v", err)
	}
	mFiltered := store.Module{
		Project:  "demo",
		Name:     "filtered-lens",
		Source:   "https://example.org/filtered",
		Schedule: "1h",
		Shape:    "components",
		Parsers:  []string{"text", "tables"},
	}
	if err := store.Add(mFiltered); err != nil {
		t.Fatalf("store.Add filtered-lens: %v", err)
	}
	if _, err := store.Put(mFiltered.Project, mFiltered.Name, filteredBytes, "application/json"); err != nil {
		t.Fatalf("store.Put filtered-lens: %v", err)
	}

	// 3. Non-HTML components module (coverage_status="unsupported" -> all structural counts null).
	nonHTMLDoc, err := pagecomp.Extract(context.Background(), pagecomp.Input{
		Body:           []byte(`{"ok":true}`),
		DocumentURL:    "https://example.org/api.json",
		ContentType:    "application/json",
		Representation: pagecomp.RepHTTPHTML,
	}, pagecomp.DefaultOptions())
	if err != nil {
		t.Fatalf("pagecomp.Extract non-html: %v", err)
	}
	nonHTMLBytes, err := nonHTMLDoc.MarshalCanonical()
	if err != nil {
		t.Fatalf("MarshalCanonical non-html: %v", err)
	}
	mJSON := store.Module{
		Project:  "demo",
		Name:     "non-html",
		Source:   "https://example.org/api.json",
		Schedule: "1h",
		Shape:    "components",
	}
	if err := store.Add(mJSON); err != nil {
		t.Fatalf("store.Add non-html: %v", err)
	}
	if _, err := store.Put(mJSON.Project, mJSON.Name, nonHTMLBytes, "application/json"); err != nil {
		t.Fatalf("store.Put non-html: %v", err)
	}

	// Assert rich-pkg row.
	rowPkg := ExtractModule(mPkg)
	if rowPkg.ID != "demo/rich-pkg" {
		t.Fatalf("unexpected ID %q", rowPkg.ID)
	}
	if rowPkg.Circumstances["coverage_status"] != "complete" || rowPkg.Circumstances["redirect_trace_captured"] != "true" {
		t.Fatalf("unexpected rich-pkg circumstances: %+v", rowPkg.Circumstances)
	}
	assertParamEq(t, rowPkg, "http_status", "200")
	assertParamEq(t, rowPkg, "redirect_hops", "2")
	assertParamEq(t, rowPkg, "scripts_count", "1")
	assertParamEq(t, rowPkg, "tables_count", "1")
	assertParamEq(t, rowPkg, "frames_count", "1")
	assertParamEq(t, rowPkg, "controls_count", "1")
	assertParamEq(t, rowPkg, "links_count", "1")
	assertParamEq(t, rowPkg, "media_count", "1")
	assertParamEq(t, rowPkg, "versions", "1")
	if rowPkg.Params["script_syntax_hits"] == nil || *rowPkg.Params["script_syntax_hits"] == "0" {
		t.Fatalf("expected non-zero script_syntax_hits, got %v", rowPkg.Params["script_syntax_hits"])
	}

	// Assert filtered-lens row: disabled lenses MUST be nil (JSON null), never "0"!
	rowFilt := ExtractModule(mFiltered)
	if rowFilt.Circumstances["coverage_status"] != "complete" {
		t.Fatalf("expected complete coverage_status on filtered-lens, got %q", rowFilt.Circumstances["coverage_status"])
	}
	if rowFilt.Circumstances["redirect_trace_captured"] != "false" {
		t.Fatalf("expected redirect_trace_captured=false, got %q", rowFilt.Circumstances["redirect_trace_captured"])
	}
	assertParamEq(t, rowFilt, "tables_count", "1")
	assertParamNull(t, rowFilt, "scripts_count")
	assertParamNull(t, rowFilt, "script_syntax_hits")
	assertParamNull(t, rowFilt, "controls_count")
	assertParamNull(t, rowFilt, "frames_count")
	assertParamNull(t, rowFilt, "links_count")
	assertParamNull(t, rowFilt, "media_count")
	assertParamNull(t, rowFilt, "redirect_hops")
	assertParamNull(t, rowFilt, "meta_refresh_count")
	assertParamNull(t, rowFilt, "js_redirect_indicator_count")

	// Verify serialized JSON encodes nil params explicitly as JSON null (not omitted, not "0").
	line, err := rowFilt.MarshalCompact()
	if err != nil {
		t.Fatalf("MarshalCompact: %v", err)
	}
	if !strings.Contains(string(line), `"scripts_count":null`) || !strings.Contains(string(line), `"redirect_hops":null`) {
		t.Fatalf("expected explicit JSON null for unobserved params, got: %s", line)
	}

	// Assert non-html row: unsupported coverage -> all structural counts null.
	rowJSON := ExtractModule(mJSON)
	if rowJSON.Circumstances["coverage_status"] != "unsupported" {
		t.Fatalf("expected unsupported coverage_status, got %q", rowJSON.Circumstances["coverage_status"])
	}
	assertParamNull(t, rowJSON, "components_emitted")
	assertParamNull(t, rowJSON, "scripts_count")
	assertParamNull(t, rowJSON, "tables_count")

	// Verify ProjectRow projects strictly to declared graph inputs while keeping null intact.
	spec := GraphSpec{
		Schema: GraphulaSchema,
		ID:     "mini-gate",
		Params: []GraphParamSpec{
			{Name: "scripts_count"},
			{Name: "tables_count"},
			{Name: "undeclared_by_tided"},
		},
		Circumstances: []GraphCircSpec{
			{Name: "coverage_status"},
			{Name: "stale"},
		},
	}
	proj := ProjectRow(rowFilt, spec)
	if len(proj.Circumstances) != 2 {
		t.Fatalf("expected 2 projected circumstances, got %+v", proj.Circumstances)
	}
	if len(proj.Params) != 3 {
		t.Fatalf("expected 3 projected params, got %+v", proj.Params)
	}
	assertParamEq(t, proj, "tables_count", "1")
	assertParamNull(t, proj, "scripts_count")
	assertParamNull(t, proj, "undeclared_by_tided")
}

func TestRunBatchFailClosedAndSandboxedExecution(t *testing.T) {
	dir := t.TempDir()
	graphPath := filepath.Join(dir, "policy.graphula.json")
	graphJSON := `{
  "schema": "graphula/v1",
  "id": "unit-policy",
  "params": [{"name": "scripts_count"}, {"name": "components_emitted"}],
  "circumstances": [{"name": "coverage_status"}],
  "nodes": []
}`
	if err := os.WriteFile(graphPath, []byte(graphJSON), 0o644); err != nil {
		t.Fatalf("write graph: %v", err)
	}

	row := FeatureRow{
		ID: "demo/test",
		Circumstances: map[string]string{
			"coverage_status": "complete",
			"extra_circ":      "dropped_by_projection",
		},
		Params: map[string]*string{
			"scripts_count":      nil,
			"components_emitted": intPtr(5),
			"extra_param":        intPtr(99),
		},
	}

	// 1. Fail closed when TIDED_GRAPHULA_BIN=none.
	t.Setenv("TIDED_GRAPHULA_BIN", "none")
	_, err := RunBatch(context.Background(), GateOptions{GraphPath: graphPath}, []FeatureRow{row})
	if !errors.Is(err, ErrGraphulaNotInstalled) {
		t.Fatalf("expected ErrGraphulaNotInstalled, got %v", err)
	}

	// 2. Fixture stub verifies stripped env ($TIDED_HOME withheld), projected JSONL on stdin, and JSON output.
	t.Setenv("TIDED_HOME", "/secret/tided-home-must-not-leak")
	stubPath := filepath.Join(dir, "fake-graphula.sh")
	stub := `#!/bin/sh
set -eu
if [ -n "${TIDED_HOME:-}" ]; then
  echo "TIDED_HOME leaked into graphula subprocess" >&2
  exit 9
fi
exec python3 -c '
import json, sys
args = sys.argv[1:]
assert args[0] == "batch", f"bad args: {args}"
assert "--input" in args and "-" in args and "--json" in args, f"missing flags: {args}"
lines = [l for l in sys.stdin.read().splitlines() if l.strip()]
assert len(lines) == 1
rec = json.loads(lines[0])
assert rec["id"] == "demo/test"
assert list(sorted(rec["circumstances"].keys())) == ["coverage_status"], rec["circumstances"]
assert list(sorted(rec["params"].keys())) == ["components_emitted", "scripts_count"], rec["params"]
assert rec["params"]["scripts_count"] is None
assert rec["params"]["components_emitted"] == "5"
print(json.dumps({"schema": "graphula/v1", "graph_a_id": "unit-policy", "total_records": 1, "items": [{"id": rec["id"], "outputs": {"decision": {"status": "unresolved", "missing": "scripts_count"}}}]}))
' "$@"
`
	if err := os.WriteFile(stubPath, []byte(stub), 0o755); err != nil {
		t.Fatalf("write stub: %v", err)
	}

	t.Setenv("TIDED_GRAPHULA_BIN", stubPath)
	out, err := RunBatch(context.Background(), GateOptions{
		GraphPath: graphPath,
		Outputs:   []string{"decision"},
	}, []FeatureRow{row})
	if err != nil {
		t.Fatalf("RunBatch with stub: %v", err)
	}
	var parsed map[string]any
	if err := json.Unmarshal(out, &parsed); err != nil {
		t.Fatalf("unmarshal gate output: %v (raw: %s)", err, out)
	}
	if parsed["schema"] != "graphula/v1" {
		t.Fatalf("unexpected output schema: %v", parsed)
	}

	// 3. Bare binary name on PATH resolves cleanly via explicit -bin and $TIDED_GRAPHULA_BIN.
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	gotPath, err := FindGraphula("fake-graphula.sh")
	if err != nil || !filepath.IsAbs(gotPath) {
		t.Fatalf("FindGraphula(bare PATH name) = (%q, %v), want absolute path", gotPath, err)
	}

	// 4. Relative binary path resolves to an absolute path so cmd.Dir=tmpDir still finds it.
	origWD, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.Chdir(origWD) }()

	t.Setenv("TIDED_GRAPHULA_BIN", "./fake-graphula.sh")
	if _, err := RunBatch(context.Background(), GateOptions{GraphPath: graphPath}, []FeatureRow{row}); err != nil {
		t.Fatalf("RunBatch with relative TIDED_GRAPHULA_BIN failed: %v", err)
	}

	// 5. Non-executable file fails closed on Unix.
	if runtime.GOOS != "windows" {
		nonExec := filepath.Join(dir, "nonexec-graphula")
		if err := os.WriteFile(nonExec, []byte("plain"), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := FindGraphula(nonExec); err == nil || !strings.Contains(err.Error(), "not executable") {
			t.Fatalf("expected not-executable error, got %v", err)
		}
	}
}

func assertParamEq(t *testing.T, row FeatureRow, key, want string) {
	t.Helper()
	got, ok := row.Params[key]
	if !ok {
		t.Fatalf("param %q missing from row %s", key, row.ID)
	}
	if got == nil {
		t.Fatalf("param %q on %s is null, want %q", key, row.ID, want)
	}
	if *got != want {
		t.Fatalf("param %q on %s = %q, want %q", key, row.ID, *got, want)
	}
}

func assertParamNull(t *testing.T, row FeatureRow, key string) {
	t.Helper()
	got, ok := row.Params[key]
	if !ok {
		t.Fatalf("param %q missing from row %s (expected explicit null)", key, row.ID)
	}
	if got != nil {
		t.Fatalf("param %q on %s = %q, want null", key, row.ID, *got)
	}
}
