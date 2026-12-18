package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tided-io/tided/internal/pagecomp"
	"github.com/tided-io/tided/internal/store"
)

func TestFeaturesAndGateCommands(t *testing.T) {
	home := t.TempDir()
	t.Setenv("TIDED_HOME", home)

	// Store a thin JS-shell HTML module with shape="components".
	shellHTML := []byte(`<!doctype html><html><body><div id="app"></div><script src="/bundle.js"></script><script>boot();</script></body></html>`)
	doc, err := pagecomp.Extract(context.Background(), pagecomp.Input{
		Body:           shellHTML,
		DocumentURL:    "https://spa.example.org/",
		ContentType:    "text/html",
		Representation: pagecomp.RepHTTPHTML,
	}, pagecomp.DefaultOptions())
	if err != nil {
		t.Fatalf("pagecomp.Extract: %v", err)
	}
	compJSON, err := doc.MarshalCanonical()
	if err != nil {
		t.Fatalf("MarshalCanonical: %v", err)
	}
	m := store.Module{
		Project:  "demo",
		Name:     "spa",
		Source:   "https://spa.example.org/",
		Schedule: "1h",
		Shape:    "components",
	}
	if err := store.Add(m); err != nil {
		t.Fatalf("store.Add: %v", err)
	}
	if _, err := store.Put(m.Project, m.Name, compJSON, "application/json"); err != nil {
		t.Fatalf("store.Put: %v", err)
	}

	// 1. `tided features -project demo`
	var featBuf bytes.Buffer
	if err := featuresCommand([]string{"-project", "demo"}, &featBuf); err != nil {
		t.Fatalf("featuresCommand: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(featBuf.String()), "\n")
	if len(lines) != 1 {
		t.Fatalf("expected 1 JSONL row, got %d: %s", len(lines), featBuf.String())
	}
	var row map[string]any
	if err := json.Unmarshal([]byte(lines[0]), &row); err != nil {
		t.Fatalf("unmarshal feature row: %v", err)
	}
	if row["id"] != "demo/spa" {
		t.Fatalf("unexpected row id: %v", row["id"])
	}
	params := row["params"].(map[string]any)
	if params["scripts_count"] != "2" {
		t.Fatalf("expected scripts_count=\"2\", got %#v", params["scripts_count"])
	}
	if params["redirect_hops"] != nil {
		t.Fatalf("expected redirect_hops=null when redirect_trace off, got %#v", params["redirect_hops"])
	}

	// 2. `tided gate` fails closed without -graph or without installed graphula binary.
	var gateBuf bytes.Buffer
	if err := gateCommand([]string{"-project", "demo"}, &gateBuf); err == nil {
		t.Fatalf("expected error when -graph omitted")
	}

	graphPath := filepath.Join(home, "esc.graphula.json")
	if err := os.WriteFile(graphPath, []byte(`{
		"schema": "graphula/v1",
		"id": "cli-test-policy",
		"params": [{"name": "scripts_count"}, {"name": "components_emitted"}],
		"circumstances": [{"name": "representation"}, {"name": "coverage_status"}],
		"nodes": []
	}`), 0o644); err != nil {
		t.Fatalf("write graph: %v", err)
	}

	t.Setenv("TIDED_GRAPHULA_BIN", "none")
	if err := gateCommand([]string{"-project", "demo", "-graph", graphPath}, &gateBuf); err == nil || !strings.Contains(err.Error(), "errored: graphula binary not installed") {
		t.Fatalf("expected fail-closed graphula not installed error, got %v", err)
	}

	// 3. `tided features -graph <path>` projects keys strictly to graph declarations.
	var projBuf bytes.Buffer
	if err := featuresCommand([]string{"-project", "demo", "-graph", graphPath}, &projBuf); err != nil {
		t.Fatalf("featuresCommand -graph: %v", err)
	}
	var projRow map[string]any
	if err := json.Unmarshal([]byte(strings.TrimSpace(projBuf.String())), &projRow); err != nil {
		t.Fatalf("unmarshal projected row: %v", err)
	}
	projParams := projRow["params"].(map[string]any)
	if len(projParams) != 2 {
		t.Fatalf("expected exactly 2 projected params, got %#v", projParams)
	}

	// 4. `tided gate -input -` reads FeatureRow JSONL from stdin and rejects malformed JSONL.
	if err := gateCommandWithStdin([]string{"-graph", graphPath, "-input", "-"}, strings.NewReader("{bad json\n"), &gateBuf); err == nil || !strings.Contains(err.Error(), "line 1") {
		t.Fatalf("expected line-numbered malformed JSONL error, got: %v", err)
	}
	fakeBin := filepath.Join(home, "fake-graphula.sh")
	if err := os.WriteFile(fakeBin, []byte("#!/bin/sh\ncat >/dev/null\nprintf '{\"schema\":\"graphula/v1\",\"items\":[{\"id\":\"probe-1\",\"outputs\":{\"action\":{\"type\":\"sym\",\"sym\":\"run_relocate\"}}}]}\\n'\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	var pipeOut bytes.Buffer
	inRow := `{"id":"probe-1","circumstances":{"representation":"http_html","coverage_status":"complete"},"params":{"scripts_count":"1","components_emitted":"2"}}` + "\n"
	if err := gateCommandWithStdin([]string{"-graph", graphPath, "-input", "-", "-bin", fakeBin, "-output", "action"}, strings.NewReader(inRow), &pipeOut); err != nil {
		t.Fatalf("gateCommandWithStdin -input -: %v", err)
	}
	if !strings.Contains(pipeOut.String(), `"run_relocate"`) {
		t.Fatalf("unexpected piped gate output: %s", pipeOut.String())
	}
}
