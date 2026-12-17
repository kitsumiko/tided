// Package search implements pluggable, BYOK (bring-your-own-key) ephemeral seed-URL search
// for `tided discover -query ... -search <provider>` (tided.search/v1).
//
// Built-in providers call official JSON APIs (Brave Search API, Google Programmable Search JSON API)
// or an operator-configured self-hosted SearXNG instance. Additional providers plug in fail-closed
// via `$TIDED_SEARCH_<UPPER_SLUG>` or `tided-search-<slug>` on PATH inside an isolated subprocess.
//
// TIDED never scrapes search-engine HTML pages and never persists third-party search snippets:
// only validated seed URLs (and optional page titles for preview output) cross into discovery.
package search

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/tided-io/tided/internal/fetch"
)

const (
	// SchemaVersion identifies the canonical search JSON wire contract.
	SchemaVersion = "tided.search/v1"

	ProviderBrave   = "brave"
	ProviderGoogle  = "google"
	ProviderSearXNG = "searxng"

	DefaultLimit   = 5
	MaxLimit       = 20
	DefaultTimeout = 20 * time.Second
	MinTimeout     = 2 * time.Second
	MaxTimeout     = 60 * time.Second

	maxQueryBytes    = 512
	maxResponseBytes = 4 << 20 // 4 MiB
)

var providerSlugRE = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,31}$`)

// Request configures one ephemeral seed-search invocation (also sent on stdin to external adapters).
type Request struct {
	Schema     string `json:"schema"`
	Provider   string `json:"provider"`
	Query      string `json:"query"`
	Limit      int    `json:"limit"`
	TimeoutMS  int64  `json:"timeout_ms,omitempty"`
	AllowLocal bool   `json:"allow_local,omitempty"`
}

// Result is one validated seed candidate returned by a search provider (no stored snippets).
type Result struct {
	URL   string `json:"url"`
	Title string `json:"title,omitempty"`
}

// Response is the canonical tided.search/v1 result document.
type Response struct {
	Schema      string   `json:"schema"`
	Provider    string   `json:"provider"`
	Query       string   `json:"query"`
	Results     []Result `json:"results"`
	FilteredOut int      `json:"filtered_out,omitempty"`
	Error       string   `json:"error,omitempty"`
}

// MarshalCanonical serializes Response as deterministic indented UTF-8 JSON with a trailing newline.
func (r Response) MarshalCanonical() ([]byte, error) {
	if r.Results == nil {
		r.Results = []Result{}
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(r); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// NormalizeProvider maps built-in aliases (for example "google-cse" -> "google") and trims whitespace.
func NormalizeProvider(name string) string {
	s := strings.ToLower(strings.TrimSpace(name))
	if s == "google-cse" {
		return ProviderGoogle
	}
	return s
}

// ValidateProvider validates a search provider name (built-in or strict lowercase external slug).
func ValidateProvider(name string) error {
	s := NormalizeProvider(name)
	if s == "" {
		return errors.New("search provider is required (want brave, google, searxng, or external slug)")
	}
	if s == ProviderBrave || s == ProviderGoogle || s == ProviderSearXNG {
		return nil
	}
	if !providerSlugRE.MatchString(s) {
		return fmt.Errorf("search provider %q: want brave, google, searxng, or lowercase slug [a-z0-9_-] (1-32 chars)", name)
	}
	return nil
}

// IsExternalProvider reports whether name selects an operator-installed external search adapter.
func IsExternalProvider(name string) bool {
	s := NormalizeProvider(name)
	return s != "" && s != ProviderBrave && s != ProviderGoogle && s != ProviderSearXNG
}

// ProviderEnvVar returns the operator environment variable used to register an external search adapter.
// Example: "tavily" -> "TIDED_SEARCH_TAVILY", "corp-wiki" -> "TIDED_SEARCH_CORP_WIKI".
func ProviderEnvVar(name string) string {
	norm := strings.ToUpper(strings.ReplaceAll(NormalizeProvider(name), "-", "_"))
	return "TIDED_SEARCH_" + norm
}

func isExecutableFile(path string) bool {
	st, err := os.Stat(path)
	if err != nil || st.IsDir() {
		return false
	}
	if runtime.GOOS == "windows" {
		return true
	}
	return st.Mode()&0o111 != 0
}

// ResolveExternalProvider locates an operator-installed external search executable for slug.
// Resolution checks only $TIDED_SEARCH_<UPPER_SLUG> and then `tided-search-<slug>` on PATH,
// failing closed when absent.
func ResolveExternalProvider(name string) (string, error) {
	if err := ValidateProvider(name); err != nil {
		return "", err
	}
	s := NormalizeProvider(name)
	if !IsExternalProvider(s) {
		return "", fmt.Errorf("search provider %q is built-in", name)
	}
	envKey := ProviderEnvVar(s)
	if envPath := strings.TrimSpace(os.Getenv(envKey)); envPath != "" {
		if p, err := exec.LookPath(envPath); err == nil {
			if abs, absErr := filepath.Abs(p); absErr == nil {
				return abs, nil
			}
			return p, nil
		}
		if isExecutableFile(envPath) {
			if abs, absErr := filepath.Abs(envPath); absErr == nil {
				return abs, nil
			}
			return envPath, nil
		}
		return "", fmt.Errorf("errored: search provider %s not installed (%s is not executable)", s, envKey)
	}
	if p, err := exec.LookPath("tided-search-" + s); err == nil {
		if abs, absErr := filepath.Abs(p); absErr == nil {
			return abs, nil
		}
		return p, nil
	}
	return "", fmt.Errorf("errored: search provider %s not installed", s)
}

// NormalizeAndValidate applies defaults and rejects invalid search parameters fail-closed.
func (r Request) NormalizeAndValidate() (Request, error) {
	if err := ValidateProvider(r.Provider); err != nil {
		return Request{}, err
	}
	r.Provider = NormalizeProvider(r.Provider)
	r.Schema = SchemaVersion

	r.Query = strings.TrimSpace(r.Query)
	if r.Query == "" {
		return Request{}, errors.New("search query must not be empty")
	}
	if len(r.Query) > maxQueryBytes {
		return Request{}, fmt.Errorf("search query exceeds %d bytes", maxQueryBytes)
	}
	if r.Limit == 0 {
		r.Limit = DefaultLimit
	}
	if r.Limit < 1 || r.Limit > MaxLimit {
		return Request{}, fmt.Errorf("search limit %d: want 1..%d", r.Limit, MaxLimit)
	}
	if r.TimeoutMS == 0 {
		r.TimeoutMS = DefaultTimeout.Milliseconds()
	}
	tDur := time.Duration(r.TimeoutMS) * time.Millisecond
	if tDur < MinTimeout || tDur > MaxTimeout {
		return Request{}, fmt.Errorf("search timeout %s: want %s..%s", tDur, MinTimeout, MaxTimeout)
	}
	if !r.AllowLocal && strings.TrimSpace(os.Getenv("TIDED_SEARCH_ALLOW_LOCAL")) == "1" {
		r.AllowLocal = true
	}
	return r, nil
}

// Execute runs one ephemeral seed search using the selected built-in or external provider.
// Credentials stay strictly inside this step and are never returned in the Response or passed to
// downstream discovery workers.
func Execute(ctx context.Context, req Request) (Response, error) {
	norm, err := req.NormalizeAndValidate()
	if err != nil {
		return Response{}, err
	}
	timeout := time.Duration(norm.TimeoutMS) * time.Millisecond
	sctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	var rawResults []Result

	switch norm.Provider {
	case ProviderBrave:
		res, err := runBrave(sctx, norm)
		if err != nil {
			return Response{}, err
		}
		rawResults = res
	case ProviderGoogle:
		res, err := runGoogle(sctx, norm)
		if err != nil {
			return Response{}, err
		}
		rawResults = res
	case ProviderSearXNG:
		res, err := runSearXNG(sctx, norm)
		if err != nil {
			return Response{}, err
		}
		rawResults = res
	default:
		res, err := runExternal(sctx, norm)
		if err != nil {
			return Response{}, err
		}
		rawResults = res
	}

	cleaned, filtered := sanitizeResults(rawResults, norm.Limit, norm.AllowLocal)
	return Response{
		Schema:      SchemaVersion,
		Provider:    norm.Provider,
		Query:       norm.Query,
		Results:     cleaned,
		FilteredOut: filtered,
	}, nil
}

func newAPIHTTPClient(timeout time.Duration) *http.Client {
	return &http.Client{
		Timeout: timeout,
		// Never follow redirects on authenticated search API requests so API keys / Bearer tokens
		// cannot be bounced to another origin.
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return errors.New("search API redirect refused")
		},
	}
}

func sanitizeTransportErr(provider string, err error, secrets ...string) error {
	if err == nil {
		return nil
	}
	var msg string
	var ue *url.Error
	if errors.As(err, &ue) && ue.Err != nil {
		// Drop ue.URL entirely so query-parameter credentials (e.g. Google CSE key=) can never leak.
		msg = fmt.Sprintf("%s search request failed: %v", provider, ue.Err)
	} else {
		msg = fmt.Sprintf("%s search request failed: %v", provider, err)
	}
	for _, s := range secrets {
		if s != "" {
			msg = strings.ReplaceAll(msg, s, "[REDACTED]")
		}
	}
	return errors.New(msg)
}

func parseEndpointURL(provider, raw string) (*url.URL, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, fmt.Errorf("%s search endpoint %q: want http or https URL", provider, raw)
	}
	return u, nil
}

func firstNonEmptyEnv(keys ...string) string {
	for _, k := range keys {
		if v := strings.TrimSpace(os.Getenv(k)); v != "" {
			return v
		}
	}
	return ""
}

func runBrave(ctx context.Context, req Request) ([]Result, error) {
	apiKey := firstNonEmptyEnv("TIDED_SEARCH_BRAVE_API_KEY", "BRAVE_API_KEY")
	if apiKey == "" {
		return nil, errors.New("brave search requires TIDED_SEARCH_BRAVE_API_KEY (or BRAVE_API_KEY)")
	}
	rawEndpoint := firstNonEmptyEnv("TIDED_SEARCH_BRAVE_URL")
	if rawEndpoint == "" {
		rawEndpoint = "https://api.search.brave.com/res/v1/web/search"
	}
	u, err := parseEndpointURL(ProviderBrave, rawEndpoint)
	if err != nil {
		return nil, err
	}
	q := u.Query()
	q.Set("q", req.Query)
	q.Set("count", strconv.Itoa(req.Limit))
	u.RawQuery = q.Encode()

	hreq, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, sanitizeTransportErr(ProviderBrave, err, apiKey)
	}
	hreq.Header.Set("Accept", "application/json")
	hreq.Header.Set("User-Agent", fetch.UserAgent)
	hreq.Header.Set("X-Subscription-Token", apiKey)

	resp, err := newAPIHTTPClient(time.Duration(req.TimeoutMS) * time.Millisecond).Do(hreq)
	if err != nil {
		return nil, sanitizeTransportErr(ProviderBrave, err, apiKey)
	}
	defer resp.Body.Close()

	body, err := readBoundedBody(resp.Body, ProviderBrave)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("brave search returned HTTP %d", resp.StatusCode)
	}

	var payload struct {
		Web struct {
			Results []struct {
				URL   string `json:"url"`
				Title string `json:"title"`
			} `json:"results"`
		} `json:"web"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, fmt.Errorf("decode brave search JSON: %w", err)
	}
	out := make([]Result, 0, len(payload.Web.Results))
	for _, item := range payload.Web.Results {
		out = append(out, Result{
			URL:   item.URL,
			Title: strings.TrimSpace(item.Title),
		})
	}
	return out, nil
}

func runGoogle(ctx context.Context, req Request) ([]Result, error) {
	apiKey := firstNonEmptyEnv("TIDED_SEARCH_GOOGLE_API_KEY", "GOOGLE_API_KEY")
	cx := firstNonEmptyEnv("TIDED_SEARCH_GOOGLE_CX", "GOOGLE_CSE_CX")
	if apiKey == "" || cx == "" {
		var missing []string
		if apiKey == "" {
			missing = append(missing, "TIDED_SEARCH_GOOGLE_API_KEY (or GOOGLE_API_KEY)")
		}
		if cx == "" {
			missing = append(missing, "TIDED_SEARCH_GOOGLE_CX (or GOOGLE_CSE_CX)")
		}
		return nil, fmt.Errorf("google search requires %s", strings.Join(missing, " and "))
	}
	rawEndpoint := firstNonEmptyEnv("TIDED_SEARCH_GOOGLE_URL")
	if rawEndpoint == "" {
		rawEndpoint = "https://www.googleapis.com/customsearch/v1"
	}
	u, err := parseEndpointURL(ProviderGoogle, rawEndpoint)
	if err != nil {
		return nil, err
	}
	num := req.Limit
	if num > 10 {
		// Google Custom Search JSON API caps `num` at 10 per single call; stay within one request.
		num = 10
	}
	q := u.Query()
	q.Set("key", apiKey)
	q.Set("cx", cx)
	q.Set("q", req.Query)
	q.Set("num", strconv.Itoa(num))
	u.RawQuery = q.Encode()

	hreq, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, sanitizeTransportErr(ProviderGoogle, err, apiKey, cx)
	}
	hreq.Header.Set("Accept", "application/json")
	hreq.Header.Set("User-Agent", fetch.UserAgent)

	resp, err := newAPIHTTPClient(time.Duration(req.TimeoutMS) * time.Millisecond).Do(hreq)
	if err != nil {
		return nil, sanitizeTransportErr(ProviderGoogle, err, apiKey, cx)
	}
	defer resp.Body.Close()

	body, err := readBoundedBody(resp.Body, ProviderGoogle)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("google search returned HTTP %d", resp.StatusCode)
	}

	var payload struct {
		Items []struct {
			Link  string `json:"link"`
			Title string `json:"title"`
		} `json:"items"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, fmt.Errorf("decode google search JSON: %w", err)
	}
	out := make([]Result, 0, len(payload.Items))
	for _, item := range payload.Items {
		out = append(out, Result{
			URL:   item.Link,
			Title: strings.TrimSpace(item.Title),
		})
	}
	return out, nil
}

func runSearXNG(ctx context.Context, req Request) ([]Result, error) {
	baseRaw := firstNonEmptyEnv("TIDED_SEARCH_SEARXNG_URL")
	if baseRaw == "" {
		return nil, errors.New("searxng search requires TIDED_SEARCH_SEARXNG_URL (for example http://127.0.0.1:8888)")
	}
	u, err := parseEndpointURL(ProviderSearXNG, baseRaw)
	if err != nil {
		return nil, err
	}
	if !strings.HasSuffix(strings.TrimRight(u.Path, "/"), "/search") {
		u.Path = strings.TrimRight(u.Path, "/") + "/search"
	}
	q := u.Query()
	q.Set("q", req.Query)
	q.Set("format", "json")
	u.RawQuery = q.Encode()

	tok := firstNonEmptyEnv("TIDED_SEARCH_SEARXNG_TOKEN")
	hreq, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, sanitizeTransportErr(ProviderSearXNG, err, tok)
	}
	hreq.Header.Set("Accept", "application/json")
	hreq.Header.Set("User-Agent", fetch.UserAgent)
	if tok != "" {
		hreq.Header.Set("Authorization", "Bearer "+tok)
	}

	resp, err := newAPIHTTPClient(time.Duration(req.TimeoutMS) * time.Millisecond).Do(hreq)
	if err != nil {
		return nil, sanitizeTransportErr(ProviderSearXNG, err, tok)
	}
	defer resp.Body.Close()

	body, err := readBoundedBody(resp.Body, ProviderSearXNG)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode == http.StatusForbidden {
		return nil, errors.New("searxng search returned HTTP 403 (ensure format=json is enabled in search.formats)")
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("searxng search returned HTTP %d", resp.StatusCode)
	}

	var payload struct {
		Results []struct {
			URL   string `json:"url"`
			Title string `json:"title"`
		} `json:"results"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, fmt.Errorf("decode searxng search JSON: %w", err)
	}
	out := make([]Result, 0, len(payload.Results))
	for _, item := range payload.Results {
		out = append(out, Result{
			URL:   item.URL,
			Title: strings.TrimSpace(item.Title),
		})
	}
	return out, nil
}

func readBoundedBody(r io.Reader, provider string) ([]byte, error) {
	b, err := io.ReadAll(io.LimitReader(r, maxResponseBytes+1))
	if err != nil {
		return nil, fmt.Errorf("read %s search response: %w", provider, err)
	}
	if len(b) > maxResponseBytes {
		return nil, fmt.Errorf("%s search response exceeded %d-byte ceiling", provider, maxResponseBytes)
	}
	return b, nil
}

type limitedBuffer struct {
	buf bytes.Buffer
	max int
}

func (l *limitedBuffer) Write(p []byte) (int, error) {
	if rem := l.max - l.buf.Len(); rem > 0 {
		if len(p) > rem {
			l.buf.Write(p[:rem])
		} else {
			l.buf.Write(p)
		}
	}
	return len(p), nil
}

func (l *limitedBuffer) String() string { return l.buf.String() }

// sanitizedSearchEnv builds a least-privilege environment for an external `tided-search-<slug>`
// subprocess: $TIDED_HOME, $HOME, and other providers' credentials are withheld; only standard
// network/proxy variables and provider-scoped `TIDED_SEARCH_<UPPER_SLUG>_*` variables pass through.
func sanitizedSearchEnv(tmpDir, slug string) []string {
	allow := []string{
		"PATH",
		"SSL_CERT_FILE",
		"SSL_CERT_DIR",
		"HTTP_PROXY",
		"HTTPS_PROXY",
		"NO_PROXY",
		"http_proxy",
		"https_proxy",
		"no_proxy",
		"SYSTEMROOT",
		"WINDIR",
	}
	env := make([]string, 0, len(allow)+6)
	env = append(env, "TMPDIR="+tmpDir, "TEMP="+tmpDir, "TMP="+tmpDir)
	for _, k := range allow {
		if v, ok := os.LookupEnv(k); ok && v != "" {
			env = append(env, k+"="+v)
		}
	}
	prefix := ProviderEnvVar(slug) + "_"
	for _, kv := range os.Environ() {
		if strings.HasPrefix(kv, prefix) {
			env = append(env, kv)
		}
	}
	return env
}

func runExternal(ctx context.Context, req Request) ([]Result, error) {
	bin, err := ResolveExternalProvider(req.Provider)
	if err != nil {
		return nil, err
	}
	tmpDir, err := os.MkdirTemp("", "tided-search-worker-*")
	if err != nil {
		return nil, fmt.Errorf("search worker temp dir: %w", err)
	}
	defer os.RemoveAll(tmpDir)

	inBytes, err := json.Marshal(req)
	if err != nil {
		return nil, fmt.Errorf("encode search request: %w", err)
	}

	wctx, wcancel := context.WithCancel(ctx)
	defer wcancel()

	cmd := exec.CommandContext(wctx, bin)
	cmd.Dir = tmpDir
	cmd.Env = sanitizedSearchEnv(tmpDir, req.Provider)
	cmd.Stdin = bytes.NewReader(inBytes)

	stdoutPipe, err := cmd.StdoutPipe()
	if err != nil {
		return nil, fmt.Errorf("search stdout pipe: %w", err)
	}
	stderr := &limitedBuffer{max: 4 << 10}
	cmd.Stderr = stderr

	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("start search provider %s: %w", req.Provider, err)
	}

	outBytes, readErr := io.ReadAll(io.LimitReader(stdoutPipe, maxResponseBytes+1))
	exceeded := len(outBytes) > maxResponseBytes
	if exceeded {
		wcancel()
		_ = stdoutPipe.Close()
	}
	waitErr := cmd.Wait()

	if exceeded {
		return nil, fmt.Errorf("search provider %s exceeded output ceiling", req.Provider)
	}
	if readErr != nil {
		return nil, fmt.Errorf("read search provider %s output: %w", req.Provider, readErr)
	}
	if waitErr != nil {
		msg := strings.TrimSpace(stderr.String())
		if len(msg) > 240 {
			msg = msg[:240]
		}
		if msg != "" {
			return nil, fmt.Errorf("search provider %s failed (%v): %s", req.Provider, waitErr, msg)
		}
		return nil, fmt.Errorf("search provider %s failed: %w", req.Provider, waitErr)
	}

	var rep Response
	if err := json.Unmarshal(outBytes, &rep); err != nil {
		return nil, fmt.Errorf("search provider %s returned malformed JSON: %w", req.Provider, err)
	}
	if rep.Error != "" {
		return nil, errors.New(rep.Error)
	}
	if rep.Schema != SchemaVersion {
		return nil, fmt.Errorf("search provider %s returned unexpected schema %q (want %q)", req.Provider, rep.Schema, SchemaVersion)
	}
	return rep.Results, nil
}

// sanitizeResults filters, normalizes, deduplicates, and caps raw search results.
// Cloud metadata / link-local / unspecified addresses and non-http(s) URLs are always dropped;
// loopback and private IP literals are dropped unless allowLocal is true.
func sanitizeResults(raw []Result, limit int, allowLocal bool) ([]Result, int) {
	out := make([]Result, 0, min(len(raw), limit))
	seen := map[string]bool{}
	filtered := 0

	for _, r := range raw {
		normURL, ok := validateSeedURL(r.URL, allowLocal)
		if !ok {
			filtered++
			continue
		}
		if seen[normURL] {
			continue
		}
		seen[normURL] = true
		title := strings.TrimSpace(r.Title)
		if len(title) > 200 {
			title = title[:200]
		}
		out = append(out, Result{
			URL:   normURL,
			Title: title,
		})
		if len(out) >= limit {
			break
		}
	}
	return out, filtered
}

func validateSeedURL(raw string, allowLocal bool) (string, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", false
	}
	u, err := url.Parse(s)
	if err != nil {
		return "", false
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return "", false
	}
	if u.User != nil {
		return "", false
	}
	host := strings.ToLower(strings.TrimSpace(u.Hostname()))
	if host == "" {
		return "", false
	}
	// Always block cloud metadata domains regardless of allowLocal; block generic .internal
	// unless allowLocal is explicitly enabled for private/enterprise search adapters.
	if host == "metadata.google.internal" || host == "metadata" {
		return "", false
	}
	if !allowLocal && strings.HasSuffix(host, ".internal") {
		return "", false
	}
	if addr, err := netip.ParseAddr(host); err == nil {
		ip := addr.Unmap()
		if ip.IsUnspecified() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsMulticast() {
			return "", false
		}
		if !allowLocal && (ip.IsLoopback() || ip.IsPrivate()) {
			return "", false
		}
	} else {
		if !allowLocal && (host == "localhost" || strings.HasSuffix(host, ".localhost")) {
			return "", false
		}
		// Reject literal IP forms that net.ParseIP accepts when netip does not.
		if ip := net.ParseIP(host); ip != nil {
			if ip.IsUnspecified() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsMulticast() {
				return "", false
			}
			if !allowLocal && (ip.IsLoopback() || ip.IsPrivate()) {
				return "", false
			}
		}
	}

	u.Scheme = scheme
	u.Host = strings.ToLower(u.Host)
	u.Fragment = ""
	if u.Path == "" {
		u.Path = "/"
	}
	return u.String(), true
}
