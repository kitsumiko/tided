// Package envelope is the read contract of docs/DESIGN.md §6.2: content travels with its freshness.
package envelope

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/tided-io/tided/internal/budget"
	"github.com/tided-io/tided/internal/store"
)

// Envelope is what every read returns, as JSON in a text block, so the freshness fields survive
// any client that shows only text.
type Envelope struct {
	LastAttempt    string   `json:"last_attempt,omitempty"`
	NextAttempt    string   `json:"next_attempt,omitempty"`
	Errors         []string `json:"errors,omitempty"`
	URI            string   `json:"uri"`
	Source         string   `json:"source,omitempty"`
	SHA256         string   `json:"sha256,omitempty"`
	ContentType    string   `json:"content_type,omitempty"`
	Binary         bool     `json:"binary,omitempty"`
	FreshAsOf      string   `json:"fresh_as_of"`
	ChangedSince   string   `json:"changed_since,omitempty"`
	Stale          bool     `json:"stale"`
	Bytes          int      `json:"bytes"`
	TokensEstimate int      `json:"tokens_estimate"`
	Truncated      bool     `json:"truncated"`
	Refused        string   `json:"refused,omitempty"`
	Content        string   `json:"content"`
}

// DefaultMaxBytes is bytes_per_read when no project budget ceiling is set.
const DefaultMaxBytes = 256 << 10

func fmtTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}

// Estimate is the token estimate for text: bytes/4, calibrated per mimeType in docs/findings-m0.md.
func Estimate(n int) int {
	if n <= 0 {
		return 0
	}
	return (n + 3) / 4
}

// IsBinary reports whether stored content should be treated as opaque binary data rather than text.
// Binary payloads (such as PDFs, archives, images, or invalid UTF-8 with NUL bytes) carry their
// digest, byte length, source, and MIME type in the envelope without dumping raw bytes as text.
func IsBinary(mimeType string, content []byte) bool {
	ct := strings.ToLower(strings.TrimSpace(mimeType))
	if i := strings.Index(ct, ";"); i >= 0 {
		ct = strings.TrimSpace(ct[:i])
	}
	switch {
	case ct == "application/pdf",
		ct == "application/octet-stream",
		ct == "application/zip",
		ct == "application/gzip",
		ct == "application/x-gzip",
		ct == "application/x-tar",
		ct == "application/wasm",
		ct == "application/vnd.ms-excel",
		ct == "application/msword",
		strings.HasPrefix(ct, "application/vnd.openxmlformats-"),
		strings.HasPrefix(ct, "audio/"),
		strings.HasPrefix(ct, "video/"),
		strings.HasPrefix(ct, "font/"):
		return true
	case strings.HasPrefix(ct, "image/") && ct != "image/svg+xml":
		return true
	}
	if len(content) == 0 {
		return false
	}
	sample := content
	if len(sample) > 8192 {
		sample = sample[:8192]
	}
	if bytes.IndexByte(sample, 0) >= 0 {
		return true
	}
	if bytes.HasPrefix(content, []byte("%PDF-")) {
		return true
	}
	return !utf8.Valid(content)
}

func sha256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// Build makes the envelope for a slice of the module's stored content without an explicit MIME type.
func Build(uri string, m store.Module, content []byte, start, maxBytes int) Envelope {
	return BuildWithMeta(uri, m, content, "", start, maxBytes)
}

// BuildWithMeta makes the envelope for a slice of stored content, attaching source, SHA-256 digest,
// and MIME content type, and withholding raw bytes when the payload is binary.
func BuildWithMeta(uri string, m store.Module, content []byte, mimeType string, start, maxBytes int) Envelope {
	s := store.GetState(m.Project, m.Name)
	ct := strings.ToLower(strings.TrimSpace(mimeType))
	if i := strings.Index(ct, ";"); i >= 0 {
		ct = strings.TrimSpace(ct[:i])
	}
	digest := sha256Hex(content)
	if IsBinary(ct, content) {
		return Envelope{
			LastAttempt:    fmtTime(s.LastAttempt),
			NextAttempt:    fmtTime(s.NextAttempt),
			Errors:         s.Errors,
			URI:            uri,
			Source:         m.Source,
			SHA256:         digest,
			ContentType:    ct,
			Binary:         true,
			FreshAsOf:      fmtTime(s.FreshAsOf),
			ChangedSince:   fmtTime(s.ChangedSince),
			Stale:          store.Stale(m, s),
			Bytes:          len(content),
			TokensEstimate: 0,
			Truncated:      false,
			Content:        "",
		}
	}
	if maxBytes <= 0 {
		maxBytes = DefaultMaxBytes
	}
	if start < 0 {
		start = 0
	}
	if start > len(content) {
		start = len(content)
	}
	end := min(start+maxBytes, len(content))
	return Envelope{
		LastAttempt:    fmtTime(s.LastAttempt),
		NextAttempt:    fmtTime(s.NextAttempt),
		Errors:         s.Errors,
		URI:            uri,
		Source:         m.Source,
		SHA256:         digest,
		ContentType:    ct,
		FreshAsOf:      fmtTime(s.FreshAsOf),
		ChangedSince:   fmtTime(s.ChangedSince),
		Stale:          store.Stale(m, s),
		Bytes:          len(content),
		TokensEstimate: Estimate(len(content)),
		Truncated:      start > 0 || end < len(content),
		Content:        string(content[start:end]),
	}
}

func (e Envelope) JSON() string {
	b, _ := json.MarshalIndent(e, "", " ")
	return string(b)
}

// Ceilings returns the project's ceilings from its stored budget, defaults where unset.
func Ceilings(project string) budget.Ceilings {
	b := store.GetBudget(project)
	c, err := budget.Parse(b.BytesPerFetch, b.BytesPerRead, b.TokensPerRead, b.TokensPerDay)
	if err != nil {
		return budget.Defaults
	}
	return c
}

// Read applies the project's ceilings for the named harness without an explicit MIME type.
func Read(uri string, m store.Module, content []byte, start, requested int, harness string) Envelope {
	return ReadWithMeta(uri, m, content, "", start, requested, harness)
}

// ReadWithMeta is the one read path: it applies the project's ceilings for the named harness,
// slices or refuses, keeps binary payloads metadata-only, and charges the day's counter with
// what it returned. A refusal is a normal envelope with content empty, truncated true and
// refused naming the ceiling (§6.2), never an error.
func ReadWithMeta(uri string, m store.Module, content []byte, mimeType string, start, requested int, harness string) Envelope {
	now := time.Now().UTC()
	d := budget.Decide(Ceilings(m.Project), harness, now, requested, Estimate)
	if d.Refused != "" {
		e := BuildWithMeta(uri, m, content, mimeType, 0, 1)
		e.Content, e.Truncated, e.Refused = "", true, d.Refused
		return e
	}
	e := BuildWithMeta(uri, m, content, mimeType, start, d.MaxBytes)
	if !e.Binary && len(e.Content) > 0 {
		_ = budget.Charge(harness, now, Estimate(len(e.Content)))
	}
	return e
}
