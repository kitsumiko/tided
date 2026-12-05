package envelope

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"testing"

	"github.com/tided-io/tided/internal/store"
)

func setupTestModule(t *testing.T, content []byte, mime string) store.Module {
	t.Helper()
	t.Setenv("TIDED_HOME", t.TempDir())
	m := store.Module{
		Project:  "envtest",
		Name:     "doc",
		Source:   "https://example.invalid/doc",
		Schedule: "1h",
		Shape:    "raw",
	}
	if err := store.Add(m); err != nil {
		t.Fatalf("store.Add: %v", err)
	}
	if _, err := store.Put(m.Project, m.Name, content, mime); err != nil {
		t.Fatalf("store.Put: %v", err)
	}
	return m
}

func TestBuildWithMetaIncludesDigestSourceAndMIME(t *testing.T) {
	body := []byte("Section 63 standard deduction\n")
	m := setupTestModule(t, body, "text/plain; charset=utf-8")
	sum := sha256.Sum256(body)
	wantSHA := hex.EncodeToString(sum[:])

	env := BuildWithMeta("tided://envtest/doc/index", m, body, "text/plain; charset=utf-8", 0, 1024)
	if env.SHA256 != wantSHA {
		t.Fatalf("sha256 = %q, want %q", env.SHA256, wantSHA)
	}
	if env.Source != m.Source {
		t.Fatalf("source = %q, want %q", env.Source, m.Source)
	}
	if env.ContentType != "text/plain" {
		t.Fatalf("content_type = %q, want text/plain", env.ContentType)
	}
	if env.Binary {
		t.Fatalf("expected text payload not to be marked binary")
	}
	if env.Content != string(body) || env.Truncated {
		t.Fatalf("unexpected content/truncated: %+v", env)
	}
	if env.FreshAsOf == "" || env.ChangedSince != "" {
		t.Fatalf("first version should have fresh_as_of set and changed_since empty: %+v", env)
	}

	var decoded map[string]any
	if err := json.Unmarshal([]byte(env.JSON()), &decoded); err != nil {
		t.Fatalf("invalid envelope JSON: %v", err)
	}
	if decoded["sha256"] != wantSHA || decoded["source"] != m.Source {
		t.Fatalf("serialized JSON missing sha256/source: %v", decoded)
	}
}

func TestBinaryPayloadWithholdsRawBytesAndZeroesTokenEstimate(t *testing.T) {
	pdf := append([]byte("%PDF-1.7\n"), make([]byte, 4096)...)
	m := setupTestModule(t, pdf, "application/pdf")
	sum := sha256.Sum256(pdf)
	wantSHA := hex.EncodeToString(sum[:])

	env := ReadWithMeta("tided://envtest/doc/index", m, pdf, "application/pdf", 0, 0, "harness-a")
	if !env.Binary {
		t.Fatalf("expected PDF to be marked binary=true")
	}
	if env.Content != "" {
		t.Fatalf("binary envelope must withhold raw bytes, got %d bytes", len(env.Content))
	}
	if env.TokensEstimate != 0 {
		t.Fatalf("binary envelope tokens_estimate = %d, want 0", env.TokensEstimate)
	}
	if env.Bytes != len(pdf) || env.SHA256 != wantSHA || env.ContentType != "application/pdf" {
		t.Fatalf("binary metadata mismatch: %+v", env)
	}
	if IsBinary("image/svg+xml", []byte("<svg></svg>")) {
		t.Fatalf("SVG text should not be classified as binary")
	}
	if !IsBinary("", []byte("%PDF-1.4\nbody")) {
		t.Fatalf("PDF magic header should be classified as binary even with empty mime")
	}
}

func TestReadWithMetaEnforcesBudgetsAndChargesDailyCounter(t *testing.T) {
	body := make([]byte, 400)
	for i := range body {
		body[i] = 'a'
	}
	m := setupTestModule(t, body, "text/plain")
	if err := store.PutBudget(m.Project, store.Budget{
		BytesPerRead:  "200B",
		TokensPerRead: 40,
		TokensPerDay:  60,
	}); err != nil {
		t.Fatalf("PutBudget: %v", err)
	}

	// Requesting more than bytes_per_read / tokens_per_read cuts the slice under tokens_per_read (<= 40 tokens).
	r1 := ReadWithMeta("tided://envtest/doc/index", m, body, "text/plain", 0, 300, "h1")
	if r1.Refused != "" || len(r1.Content) == 0 || Estimate(len(r1.Content)) > 40 || !r1.Truncated {
		t.Fatalf("expected truncated slice under tokens_per_read, got len=%d est=%d refused=%q trunc=%v", len(r1.Content), Estimate(len(r1.Content)), r1.Refused, r1.Truncated)
	}

	// Second read pushes charged tokens past 60 tokens_per_day.
	r2 := ReadWithMeta("tided://envtest/doc/index", m, body, "text/plain", len(r1.Content), 0, "h1")
	if r2.Refused != "" || len(r2.Content) == 0 || Estimate(len(r2.Content)) > 40 {
		t.Fatalf("expected bounded second slice, got len=%d refused=%q", len(r2.Content), r2.Refused)
	}

	// Third read for same harness is refused outright by tokens_per_day.
	r3 := ReadWithMeta("tided://envtest/doc/index", m, body, "text/plain", 0, 0, "h1")
	if r3.Refused != "tokens_per_day" || r3.Content != "" || !r3.Truncated {
		t.Fatalf("expected tokens_per_day refusal, got %+v", r3)
	}

	// Another harness has an independent counter (also exercising Read wrapper).
	r4 := Read("tided://envtest/doc/index", m, body, 0, 0, "h2")
	if r4.Refused != "" || len(r4.Content) == 0 {
		t.Fatalf("independent harness should not be refused: %+v", r4)
	}
}
