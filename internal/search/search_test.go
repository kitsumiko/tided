package search

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestValidateProvider(t *testing.T) {
	valid := []string{"brave", "google", "google-cse", "searxng", "tavily", "corp_wiki-1"}
	for _, p := range valid {
		if err := ValidateProvider(p); err != nil {
			t.Fatalf("ValidateProvider(%q) unexpected error: %v", p, err)
		}
	}
	if got := NormalizeProvider("google-cse"); got != ProviderGoogle {
		t.Fatalf("NormalizeProvider(google-cse) = %q, want %q", got, ProviderGoogle)
	}
	invalid := []string{"", "   ", "../evil", "/bin/sh", "has space", "bad$slug", "-leading-dash"}
	for _, p := range invalid {
		if err := ValidateProvider(p); err == nil {
			t.Fatalf("ValidateProvider(%q) expected error, got nil", p)
		}
	}
}

func TestSanitizeResultsSSRFAndHygiene(t *testing.T) {
	raw := []Result{
		{URL: "https://Example.ORG/docs#frag", Title: "Example Docs"},
		{URL: "https://example.org/docs#other", Title: "Duplicate"},
		{URL: "http://169.254.169.254/latest/meta-data/", Title: "AWS IMDS"},
		{URL: "http://metadata.google.internal/computeMetadata/v1/", Title: "GCP Metadata"},
		{URL: "http://127.0.0.1:8080/admin", Title: "Loopback"},
		{URL: "http://[::ffff:127.0.0.1]/secret", Title: "Mapped Loopback"},
		{URL: "http://10.0.0.5/internal", Title: "RFC1918"},
		{URL: "http://localhost:3000/", Title: "Localhost"},
		{URL: "javascript:alert(1)", Title: "XSS"},
		{URL: "file:///etc/passwd", Title: "File"},
		{URL: "https://user:pass@example.com/a", Title: "Userinfo"},
		{URL: "https://docs.corp.internal/wiki", Title: "Internal Domain"},
		{URL: "https://www.govinfo.gov/rss/uscode.xml", Title: "GovInfo"},
	}

	got, filtered := sanitizeResults(raw, 10, false)
	if len(got) != 2 {
		t.Fatalf("allowLocal=false got %d results (%+v), want 2", len(got), got)
	}
	if got[0].URL != "https://example.org/docs" || got[1].URL != "https://www.govinfo.gov/rss/uscode.xml" {
		t.Fatalf("unexpected cleaned URLs: %+v", got)
	}
	if filtered != 10 {
		t.Fatalf("filtered = %d, want 10", filtered)
	}

	// With allowLocal=true, loopback & .internal are allowed, but cloud metadata / link-local / file / javascript remain blocked.
	gotLocal, _ := sanitizeResults(raw, 20, true)
	for _, r := range gotLocal {
		if strings.Contains(r.URL, "169.254.169.254") || strings.Contains(r.URL, "metadata.google.internal") ||
			strings.HasPrefix(r.URL, "javascript:") || strings.HasPrefix(r.URL, "file:") || strings.Contains(r.URL, "user:pass@") {
			t.Fatalf("allowLocal=true leaked forbidden URL: %q", r.URL)
		}
	}
	foundLoopback := false
	for _, r := range gotLocal {
		if r.URL == "http://127.0.0.1:8080/admin" {
			foundLoopback = true
		}
	}
	if !foundLoopback {
		t.Fatalf("allowLocal=true should retain loopback fixture URL, got %+v", gotLocal)
	}
}

func TestBraveSearchFixtureAndAuthFailClosed(t *testing.T) {
	t.Setenv("TIDED_SEARCH_BRAVE_API_KEY", "")
	t.Setenv("BRAVE_API_KEY", "")
	if _, err := Execute(context.Background(), Request{Provider: "brave", Query: "us code"}); err == nil {
		t.Fatal("expected error when brave API key is missing")
	}

	var gotToken, gotQuery, gotCount string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotToken = r.Header.Get("X-Subscription-Token")
		gotQuery = r.URL.Query().Get("q")
		gotCount = r.URL.Query().Get("count")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"web": {
				"results": [
					{"url": "https://uscode.house.gov/download.html#top", "title": "House OLRC", "description": "DO NOT STORE SNIPPET"},
					{"url": "http://169.254.169.254/latest/meta-data/", "title": "IMDS"},
					{"url": "https://www.govinfo.gov/app/collection/USCODE", "title": "GovInfo USCODE"}
				]
			}
		}`))
	}))
	defer srv.Close()

	t.Setenv("TIDED_SEARCH_BRAVE_API_KEY", "test-brave-secret")
	t.Setenv("TIDED_SEARCH_BRAVE_URL", srv.URL)

	rep, err := Execute(context.Background(), Request{Provider: "brave", Query: "us code title 26", Limit: 5})
	if err != nil {
		t.Fatalf("Execute(brave) error: %v", err)
	}
	if gotToken != "test-brave-secret" || gotQuery != "us code title 26" || gotCount != "5" {
		t.Fatalf("unexpected request token=%q q=%q count=%q", gotToken, gotQuery, gotCount)
	}
	if rep.Schema != SchemaVersion || rep.Provider != ProviderBrave {
		t.Fatalf("unexpected response header: %+v", rep)
	}
	if len(rep.Results) != 2 || rep.FilteredOut != 1 {
		t.Fatalf("got %d results (filtered %d): %+v", len(rep.Results), rep.FilteredOut, rep.Results)
	}
	rawJSON, _ := rep.MarshalCanonical()
	if strings.Contains(string(rawJSON), "DO NOT STORE SNIPPET") {
		t.Fatalf("response must not retain third-party snippets: %s", string(rawJSON))
	}
}

func TestBraveSearchRefusesRedirect(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "https://other.invalid/steal", http.StatusFound)
	}))
	defer srv.Close()

	t.Setenv("TIDED_SEARCH_BRAVE_API_KEY", "super-secret-brave-key")
	t.Setenv("TIDED_SEARCH_BRAVE_URL", srv.URL)

	_, err := Execute(context.Background(), Request{Provider: "brave", Query: "test"})
	if err == nil {
		t.Fatal("expected error on redirect from search API")
	}
	if strings.Contains(err.Error(), "super-secret-brave-key") {
		t.Fatalf("secret leaked in error: %v", err)
	}
}

func TestGoogleSearchFixtureAndNoSecretLeakInError(t *testing.T) {
	t.Setenv("TIDED_SEARCH_GOOGLE_API_KEY", "")
	t.Setenv("GOOGLE_API_KEY", "")
	t.Setenv("TIDED_SEARCH_GOOGLE_CX", "")
	t.Setenv("GOOGLE_CSE_CX", "")
	if _, err := Execute(context.Background(), Request{Provider: "google-cse", Query: "tax"}); err == nil {
		t.Fatal("expected error when google API key and cx are missing")
	}

	var gotKey, gotCX, gotNum string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotKey = r.URL.Query().Get("key")
		gotCX = r.URL.Query().Get("cx")
		gotNum = r.URL.Query().Get("num")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"items": [
				{"link": "https://www.irs.gov/irb", "title": "IRS IRB", "snippet": "DROP ME"}
			]
		}`))
	}))
	defer srv.Close()

	t.Setenv("TIDED_SEARCH_GOOGLE_API_KEY", "gsecret-999")
	t.Setenv("TIDED_SEARCH_GOOGLE_CX", "cx-123")
	t.Setenv("TIDED_SEARCH_GOOGLE_URL", srv.URL)

	rep, err := Execute(context.Background(), Request{Provider: "google-cse", Query: "irs bulletin", Limit: 15})
	if err != nil {
		t.Fatalf("Execute(google) error: %v", err)
	}
	if gotKey != "gsecret-999" || gotCX != "cx-123" || gotNum != "10" {
		t.Fatalf("unexpected google params key=%q cx=%q num=%q (want num capped at 10)", gotKey, gotCX, gotNum)
	}
	if rep.Provider != ProviderGoogle || len(rep.Results) != 1 || rep.Results[0].URL != "https://www.irs.gov/irb" {
		t.Fatalf("unexpected google response: %+v", rep)
	}

	// Now force a transport failure and verify the query-param secret is never echoed in the error.
	closedURL := srv.URL
	srv.Close()
	t.Setenv("TIDED_SEARCH_GOOGLE_URL", closedURL)
	_, err = Execute(context.Background(), Request{Provider: "google", Query: "irs bulletin"})
	if err == nil {
		t.Fatal("expected transport error against closed server")
	}
	if strings.Contains(err.Error(), "gsecret-999") || strings.Contains(err.Error(), "cx-123") {
		t.Fatalf("Google credentials leaked into error string: %v", err)
	}
}

func TestSearXNGFixtureAnd403Handling(t *testing.T) {
	t.Setenv("TIDED_SEARCH_SEARXNG_URL", "")
	if _, err := Execute(context.Background(), Request{Provider: "searxng", Query: "test"}); err == nil {
		t.Fatal("expected error when TIDED_SEARCH_SEARXNG_URL is missing")
	}

	var gotPath, gotFormat, gotAuth string
	statusCode := http.StatusOK
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotFormat = r.URL.Query().Get("format")
		gotAuth = r.Header.Get("Authorization")
		if statusCode != http.StatusOK {
			w.WriteHeader(statusCode)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"results": [
				{"url": "https://example.org/feed.xml", "title": "Example Feed", "content": "ignored"},
				{"url": "http://127.0.0.1:6379/", "title": "Local SSRF must drop even when SearXNG is on loopback"},
				{"url": "http://10.0.0.1/admin", "title": "RFC1918 SSRF must drop"}
			]
		}`))
	}))
	defer srv.Close()

	t.Setenv("TIDED_SEARCH_SEARXNG_URL", srv.URL)
	t.Setenv("TIDED_SEARCH_SEARXNG_TOKEN", "bearer-tok")
	t.Setenv("TIDED_SEARCH_ALLOW_LOCAL", "")

	rep, err := Execute(context.Background(), Request{Provider: "searxng", Query: "example feed"})
	if err != nil {
		t.Fatalf("Execute(searxng) error: %v", err)
	}
	if gotPath != "/search" || gotFormat != "json" || gotAuth != "Bearer bearer-tok" {
		t.Fatalf("unexpected searxng request path=%q format=%q auth=%q", gotPath, gotFormat, gotAuth)
	}
	if len(rep.Results) != 1 || rep.Results[0].URL != "https://example.org/feed.xml" || rep.FilteredOut != 2 {
		t.Fatalf("expected loopback/RFC1918 results dropped from local SearXNG, got %+v", rep)
	}

	statusCode = http.StatusForbidden
	_, err = Execute(context.Background(), Request{Provider: "searxng", Query: "example feed"})
	if err == nil || !strings.Contains(err.Error(), "format=json") {
		t.Fatalf("expected actionable 403 format=json error, got: %v", err)
	}
}

func TestExternalProviderIsolationAndFailClosed(t *testing.T) {
	if _, err := Execute(context.Background(), Request{Provider: "missing-provider", Query: "test"}); err == nil || !strings.Contains(err.Error(), "not installed") {
		t.Fatalf("expected fail-closed not installed error, got: %v", err)
	}
	if runtime.GOOS == "windows" {
		t.Skip("POSIX shell fixture")
	}

	dir := t.TempDir()
	bin := filepath.Join(dir, "adapter.sh")
	script := `#!/bin/sh
set -eu
if [ -n "${TIDED_HOME:-}" ] || [ -n "${HOME:-}" ] || [ -n "${TIDED_SEARCH_BRAVE_API_KEY:-}" ]; then
  echo "LEAKED_ENV" >&2
  exit 99
fi
if [ "${TIDED_SEARCH_CUSTOM_API_KEY:-}" != "scoped-secret" ]; then
  echo "MISSING_SCOPED_KEY" >&2
  exit 98
fi
if [ -n "$(ls -A .)" ]; then
  echo "NON_EMPTY_WORKDIR" >&2
  exit 97
fi
cat >/dev/null
printf '{"schema":"tided.search/v1","provider":"custom","query":"test","results":[{"url":"https://example.org/a","title":"A"},{"url":"http://127.0.0.1:9999/ssrf","title":"SSRF"},{"url":"http://169.254.169.254/latest/meta-data/","title":"IMDS"}]}\n'
`
	if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}

	t.Setenv("TIDED_HOME", "/tmp/should-not-leak")
	t.Setenv("TIDED_SEARCH_BRAVE_API_KEY", "other-provider-secret")
	t.Setenv("TIDED_SEARCH_CUSTOM", bin)
	t.Setenv("TIDED_SEARCH_CUSTOM_API_KEY", "scoped-secret")
	t.Setenv("TIDED_SEARCH_ALLOW_LOCAL", "")

	rep, err := Execute(context.Background(), Request{Provider: "custom", Query: "test", Limit: 5})
	if err != nil {
		t.Fatalf("Execute(custom) error: %v", err)
	}
	if len(rep.Results) != 1 || rep.Results[0].URL != "https://example.org/a" || rep.FilteredOut != 2 {
		b, _ := json.Marshal(rep)
		t.Fatalf("expected SSRF loopback+IMDS filtered out, got %s", string(b))
	}
}
