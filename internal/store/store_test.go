package store

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestStoreConditionalValidatorsAndErrorStaleness(t *testing.T) {
	t.Setenv("TIDED_HOME", t.TempDir())

	m := Module{
		Project:  "cond",
		Name:     "idx",
		Source:   "https://example.invalid/downloads.html",
		Schedule: "24h",
		Shape:    "links",
	}
	if err := Add(m); err != nil {
		t.Fatal(err)
	}

	// TouchNotModified must fail closed before any baseline snapshot exists.
	if err := TouchNotModified(m.Project, m.Name, `"v1"`, ""); err == nil || !strings.Contains(err.Error(), "baseline") {
		t.Fatalf("expected fail-closed error on empty store TouchNotModified, got %v", err)
	}

	// Store v1 with HTTP validators.
	changed, err := PutFilesWithValidators(
		m.Project,
		m.Name,
		[]File{{Path: Path, Content: []byte("https://example.invalid/a.zip\tA\n"), MIMEType: "text/plain"}},
		`W/"etag-1"`,
		"Mon, 01 Dec 2026 00:00:00 GMT",
	)
	if err != nil || !changed {
		t.Fatalf("put v1: changed=%v err=%v", changed, err)
	}
	st1 := GetState(m.Project, m.Name)
	if st1.Versions != 1 || st1.ETag != `W/"etag-1"` || st1.LastModified != "Mon, 01 Dec 2026 00:00:00 GMT" {
		t.Fatalf("unexpected v1 state: %+v", st1)
	}
	if Stale(m, st1) {
		t.Fatalf("expected fresh module after v1, got stale")
	}

	// Fetch error inside the 24h schedule window must fail closed with Stale=true and non-empty Errors.
	RecordAttempt(m.Project, m.Name, errors.New("status 503"))
	stErr := GetState(m.Project, m.Name)
	if len(stErr.Errors) != 1 || !Stale(m, stErr) {
		t.Fatalf("expected stale=true and 1 error after 503, got stale=%v errors=%v", Stale(m, stErr), stErr.Errors)
	}

	// Conditional 304 Not Modified without new ETag refreshes FreshAsOf, clears Errors, preserves ETag and Versions=1.
	time.Sleep(15 * time.Millisecond)
	if err := TouchNotModified(m.Project, m.Name, "", ""); err != nil {
		t.Fatalf("TouchNotModified: %v", err)
	}
	st304 := GetState(m.Project, m.Name)
	if st304.Versions != 1 || !st304.ChangedSince.IsZero() || len(st304.Errors) != 0 || Stale(m, st304) {
		t.Fatalf("unexpected state after 304: stale=%v state=%+v", Stale(m, st304), st304)
	}
	if !st304.FreshAsOf.After(st1.FreshAsOf) {
		t.Fatalf("expected fresh_as_of to advance on 304: before=%s after=%s", st1.FreshAsOf, st304.FreshAsOf)
	}
	if st304.ETag != `W/"etag-1"` || st304.LastModified != "Mon, 01 Dec 2026 00:00:00 GMT" {
		t.Fatalf("expected prior validators preserved when 304 omits them: %+v", st304)
	}

	// Conditional 304 with a rotated ETag updates ETag while keeping Versions=1.
	if err := TouchNotModified(m.Project, m.Name, `"etag-2"`, ""); err != nil {
		t.Fatalf("TouchNotModified rotated: %v", err)
	}
	if got := GetState(m.Project, m.Name).ETag; got != `"etag-2"` {
		t.Fatalf("expected updated ETag %q, got %q", `"etag-2"`, got)
	}

	// If versions/ is missing on disk, TouchNotModified must fail closed AND clear stale validators
	// so the next poll performs an unconditional GET instead of looping on 304 forever.
	if err := os.RemoveAll(filepath.Join(Root(), "modules", m.Project, m.Name, "versions")); err != nil {
		t.Fatalf("remove versions: %v", err)
	}
	if err := TouchNotModified(m.Project, m.Name, `"etag-2"`, "Mon, 01 Dec 2026 00:00:00 GMT"); err == nil || !strings.Contains(err.Error(), "baseline") {
		t.Fatalf("expected missing-baseline error after versions removal, got %v", err)
	}
	stCleared := GetState(m.Project, m.Name)
	if stCleared.ETag != "" || stCleared.LastModified != "" {
		t.Fatalf("expected stale validators cleared after missing-baseline 304, got etag=%q lm=%q", stCleared.ETag, stCleared.LastModified)
	}
}
