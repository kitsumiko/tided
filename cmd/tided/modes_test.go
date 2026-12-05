package main

import (
	"testing"

	"github.com/tided-io/tided/internal/store"
)

func TestWorkerRequestAndDedupeKeyForCoreModes(t *testing.T) {
	base := store.Module{
		Source:     "https://example.org/fares",
		Shape:      "components",
		Driver:     "http",
		RenderWait: "2500ms",
		Capture:    "package",
		Tools:      []string{"redirect_trace"},
		Parsers:    []string{"text", "tables"},
	}
	st := store.State{Versions: 1, ETag: `"v1"`, LastModified: "Mon, 01 Dec 2026 00:00:00 GMT"}

	req := workerReqForModuleWithState(base, 4<<20, st)
	if req.Driver != "http" || req.RenderWaitMS != 2500 || req.Capture != "package" || len(req.Tools) != 1 || req.ETag != `"v1"` {
		t.Fatalf("unexpected worker request: %+v", req)
	}

	// External driver and screenshot capture must not attach HTTP conditional validators.
	ext := base
	ext.Driver = "playwright"
	reqExt := workerReqForModuleWithState(ext, 4<<20, st)
	if reqExt.ETag != "" || reqExt.LastModified != "" {
		t.Fatalf("external driver should not receive conditional validators: %+v", reqExt)
	}

	shot := base
	shot.Capture = "screenshot"
	reqShot := workerReqForModuleWithState(shot, 4<<20, st)
	if reqShot.ETag != "" {
		t.Fatalf("screenshot capture should not receive conditional validators: %+v", reqShot)
	}

	// Dedupe key distinguishes capture mode, tools, driver, and render_wait.
	if workerDedupeKey(base) == workerDedupeKey(ext) {
		t.Fatal("dedupe key failed to distinguish driver")
	}
	if workerDedupeKey(base) == workerDedupeKey(shot) {
		t.Fatal("dedupe key failed to distinguish capture mode")
	}
	diffWait := base
	diffWait.RenderWait = "4000ms"
	if workerDedupeKey(base) == workerDedupeKey(diffWait) {
		t.Fatal("dedupe key failed to distinguish render_wait")
	}

	// Dedupe key canonicalizes order/duplicates of tools and parsers (R-05).
	orderA := base
	orderA.Tools = []string{"redirect_trace", "screenshot"}
	orderA.Parsers = []string{"text", "tables"}
	orderB := base
	orderB.Tools = []string{"Screenshot", "redirect_trace", "screenshot"}
	orderB.Parsers = []string{"tables", "TEXT"}
	if workerDedupeKey(orderA) != workerDedupeKey(orderB) {
		t.Fatalf("dedupe key failed to canonicalize tools/parsers order: %q != %q", workerDedupeKey(orderA), workerDedupeKey(orderB))
	}
}
