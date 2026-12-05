package fetch

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func textResponse(status int, ct, body string) *http.Response {
	h := make(http.Header)
	if ct != "" {
		h.Set("Content-Type", ct)
	}
	return &http.Response{
		StatusCode: status,
		Header:     h,
		Body:       io.NopCloser(strings.NewReader(body)),
	}
}

func redirectResponse(status int, loc string) *http.Response {
	h := make(http.Header)
	h.Set("Location", loc)
	return &http.Response{
		StatusCode: status,
		Header:     h,
		Body:       io.NopCloser(strings.NewReader("")),
	}
}

func newTestClient(rt roundTripFunc) (*Client, *time.Time, *[]time.Duration) {
	now := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	var sleeps []time.Duration
	c := NewClient()
	c.HTTPClient = &http.Client{
		Transport: rt,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	c.MinInterval = 100 * time.Millisecond
	c.Now = func() time.Time { return now }
	c.Sleep = func(_ context.Context, d time.Duration) error {
		sleeps = append(sleeps, d)
		now = now.Add(d)
		return nil
	}
	return c, &now, &sleeps
}

func TestFetchBytesPerFetchCeiling(t *testing.T) {
	payload := strings.Repeat("a", 1024)
	c, _, _ := newTestClient(func(r *http.Request) (*http.Response, error) {
		switch r.URL.Path {
		case "/robots.txt":
			return textResponse(http.StatusNotFound, "text/plain", ""), nil
		case "/exact":
			return textResponse(http.StatusOK, "text/plain", payload), nil
		case "/over":
			return textResponse(http.StatusOK, "text/plain", payload+"x"), nil
		default:
			return textResponse(http.StatusNotFound, "text/plain", ""), nil
		}
	})

	body, ct, finalURL, err := c.Fetch(context.Background(), "https://example.invalid/exact", 1024)
	if err != nil {
		t.Fatalf("expected exact-limit fetch to succeed, got %v", err)
	}
	if len(body) != 1024 || ct != "text/plain" || finalURL != "https://example.invalid/exact" {
		t.Fatalf("unexpected response: len=%d ct=%q url=%q", len(body), ct, finalURL)
	}

	if _, _, _, err := c.Fetch(context.Background(), "https://example.invalid/over", 1024); err == nil || !strings.Contains(err.Error(), "bytes_per_fetch") {
		t.Fatalf("expected bytes_per_fetch failure, got %v", err)
	}

	// Unset (0) falls back cleanly to MaxBytes.
	if body, _, _, err := c.Fetch(context.Background(), "https://example.invalid/over", 0); err != nil || len(body) != 1025 {
		t.Fatalf("expected default MaxBytes fallback to succeed, got len=%d err=%v", len(body), err)
	}
}

func TestFetchRobotsDisallowRedirectAndCrawlDelay(t *testing.T) {
	hits := map[string]int{}
	c, _, sleeps := newTestClient(func(r *http.Request) (*http.Response, error) {
		hits[r.URL.Host+r.URL.Path]++
		switch r.URL.Host {
		case "blocked.invalid":
			if r.URL.Path == "/robots.txt" {
				return textResponse(http.StatusOK, "text/plain", "User-agent: *\nDisallow: /secret\n"), nil
			}
			return textResponse(http.StatusOK, "text/html", "<p>secret</p>"), nil
		case "redir.invalid":
			switch r.URL.Path {
			case "/robots.txt":
				return textResponse(http.StatusOK, "text/plain", "User-agent: tided\nDisallow: /private\n"), nil
			case "/start":
				return redirectResponse(http.StatusFound, "/private/doc"), nil
			default:
				return textResponse(http.StatusOK, "text/html", "<p>private</p>"), nil
			}
		case "slow.invalid":
			if r.URL.Path == "/robots.txt" {
				return textResponse(http.StatusOK, "text/plain", "User-agent: *\nCrawl-delay: 2\n"), nil
			}
			return textResponse(http.StatusOK, "text/plain", "ok"), nil
		case "too-slow.invalid":
			if r.URL.Path == "/robots.txt" {
				return textResponse(http.StatusOK, "text/plain", "User-agent: *\nCrawl-delay: 120\n"), nil
			}
			return textResponse(http.StatusOK, "text/plain", "ok"), nil
		case "broken-robots.invalid":
			return textResponse(http.StatusInternalServerError, "text/plain", "err"), nil
		default:
			return textResponse(http.StatusNotFound, "text/plain", ""), nil
		}
	})

	if _, _, _, err := c.Fetch(context.Background(), "https://blocked.invalid/secret/file", 4096); err == nil || !strings.Contains(err.Error(), "robots.txt") {
		t.Fatalf("expected robots disallow error, got %v", err)
	}
	if hits["blocked.invalid/secret/file"] != 0 {
		t.Fatalf("disallowed path was fetched %d times", hits["blocked.invalid/secret/file"])
	}

	if _, _, _, err := c.Fetch(context.Background(), "https://redir.invalid/start", 4096); err == nil || !strings.Contains(err.Error(), "robots.txt") {
		t.Fatalf("expected redirect target to be blocked by robots.txt, got %v", err)
	}
	if hits["redir.invalid/private/doc"] != 0 {
		t.Fatalf("redirected disallowed path was fetched %d times", hits["redir.invalid/private/doc"])
	}

	if _, _, _, err := c.Fetch(context.Background(), "https://too-slow.invalid/index", 4096); err == nil || !strings.Contains(err.Error(), "crawl-delay") {
		t.Fatalf("expected excessive crawl-delay rejection, got %v", err)
	}

	if _, _, _, err := c.Fetch(context.Background(), "https://broken-robots.invalid/index", 4096); err == nil {
		t.Fatalf("expected HTTP 500 on robots.txt to fail closed")
	}

	*sleeps = nil
	if _, _, _, err := c.Fetch(context.Background(), "https://slow.invalid/page", 4096); err != nil {
		t.Fatalf("expected Crawl-delay: 2 fetch to succeed, got %v", err)
	}
	if len(*sleeps) != 1 || (*sleeps)[0] != 2*time.Second {
		t.Fatalf("expected single 2s politeness sleep after robots.txt, got %v", *sleeps)
	}
}

func TestFetchPerOriginPoliteness(t *testing.T) {
	c, _, sleeps := newTestClient(func(r *http.Request) (*http.Response, error) {
		if r.URL.Path == "/robots.txt" {
			return textResponse(http.StatusNotFound, "text/plain", ""), nil
		}
		return textResponse(http.StatusOK, "text/plain", "ok"), nil
	})
	c.MinInterval = 250 * time.Millisecond

	if _, _, _, err := c.Fetch(context.Background(), "https://a.invalid/one", 4096); err != nil {
		t.Fatal(err)
	}
	// robots.txt + /one on a.invalid => 1 sleep of 250ms.
	if len(*sleeps) != 1 || (*sleeps)[0] != 250*time.Millisecond {
		t.Fatalf("expected one 250ms sleep on first origin fetch, got %v", *sleeps)
	}

	// Second request on a.invalid (robots cached) => waits 250ms.
	if _, _, _, err := c.Fetch(context.Background(), "https://a.invalid/two", 4096); err != nil {
		t.Fatal(err)
	}
	if len(*sleeps) != 2 || (*sleeps)[1] != 250*time.Millisecond {
		t.Fatalf("expected second 250ms sleep on same origin, got %v", *sleeps)
	}

	// First request to distinct origin b.invalid does NOT wait for a.invalid's timer on robots.txt;
	// only waits between b.invalid/robots.txt and b.invalid/one.
	if _, _, _, err := c.Fetch(context.Background(), "https://b.invalid/one", 4096); err != nil {
		t.Fatal(err)
	}
	if len(*sleeps) != 3 || (*sleeps)[2] != 250*time.Millisecond {
		t.Fatalf("expected distinct origin not to inherit a.invalid timer, got %v", *sleeps)
	}
}

func TestLinksShapeResolutionChromeInvarianceAndChangeDetection(t *testing.T) {
	baseURL := "https://publisher.invalid/download/index.html"

	pageV1 := `<!doctype html>
<html>
<head>
  <title>Statutory Downloads</title>
  <style>.banner { color: red; }</style>
  <script>var hidden = '<a href="evil.zip">ignore</a>';</script>
</head>
<body>
  <div class="banner">System notice: generated 2026-11-30 08:00 UTC</div>
  <nav>Navigation text only (no links)</nav>
  <main>
    <ul>
      <li><a href="releasepoints/us/pl/118/274/xml_usc26@118-274.zip">  Title 26
          XML  (Pub. L. 118-274)  </a></li>
      <li><a href="releasepoints/us/pl/118/274/xml_usc26@118-274.zip#top">Title 26 XML (Pub. L. 118-274)</a></li>
      <li><a href="/classification/tables.html">Classification Tables</a></li>
      <li><a href="https://ARCHIVE.INVALID/pub/notes.pdf">Release Notes</a></li>
      <li><a href="../readme.txt" aria-label="Download Guide"></a></li>
      <li><a href="#section2">Skip to section</a></li>
      <li><a href="javascript:void(0)">JS Link</a></li>
      <li><a href="mailto:help@publisher.invalid">Email</a></li>
    </ul>
  </main>
  <footer>Updated 2026-11-30</footer>
</body>
</html>`

	// Cosmetic chrome changes only (banner, footer timestamp, layout divs, link order reversed).
	pageV1ChromeOnly := `<!doctype html>
<html>
<head><title>Statutory Downloads — Maintenance Banner</title></head>
<body>
  <header class="alert-2026">Banner changed on 2026-12-01 12:34:56 UTC — planned maintenance!</header>
  <section class="wrapper">
    <p>Added explanatory paragraph with zero new links.</p>
    <a href="https://archive.invalid/pub/notes.pdf">Release Notes</a>
    <a href="../readme.txt" aria-label="Download Guide"></a>
    <a href="/classification/tables.html">Classification   Tables</a>
    <a href="releasepoints/us/pl/118/274/xml_usc26@118-274.zip">Title 26 XML (Pub. L. 118-274)</a>
  </section>
  <footer>Copyright 2026-12-01 — Build #9942</footer>
</body>
</html>`

	// New release .zip link added.
	pageV2NewRelease := strings.Replace(
		pageV1ChromeOnly,
		"</section>",
		`<a href="releasepoints/us/pl/119/120/xml_usc26@119-120.zip">Title 26 XML (Pub. L. 119-120)</a></section>`,
		1,
	)

	outV1, mime1 := ShapeWithBase("links", []byte(pageV1), "text/html", baseURL)
	if mime1 != "text/plain" {
		t.Fatalf("expected text/plain mime, got %q", mime1)
	}
	wantV1 := strings.Join([]string{
		"https://archive.invalid/pub/notes.pdf\tRelease Notes",
		"https://publisher.invalid/classification/tables.html\tClassification Tables",
		"https://publisher.invalid/download/releasepoints/us/pl/118/274/xml_usc26@118-274.zip\tTitle 26 XML (Pub. L. 118-274)",
		"https://publisher.invalid/readme.txt\tDownload Guide",
	}, "\n") + "\n"
	if string(outV1) != wantV1 {
		t.Fatalf("unexpected links output:\ngot:\n%s\nwant:\n%s", string(outV1), wantV1)
	}

	outChrome, _ := ShapeWithBase("links", []byte(pageV1ChromeOnly), "text/html", baseURL)
	sha1 := sha256Hex(outV1)
	shaChrome := sha256Hex(outChrome)
	if string(outChrome) != string(outV1) || shaChrome != sha1 {
		t.Fatalf("chrome-only HTML change altered canonical output:\nv1 (%s):\n%s\nchrome (%s):\n%s", sha1, outV1, shaChrome, outChrome)
	}

	outV2, _ := ShapeWithBase("links", []byte(pageV2NewRelease), "text/html", baseURL)
	sha2 := sha256Hex(outV2)
	if sha2 == sha1 {
		t.Fatalf("adding new release .zip link did not change content_sha256 (%s)", sha2)
	}
	if !strings.Contains(string(outV2), "https://publisher.invalid/download/releasepoints/us/pl/119/120/xml_usc26@119-120.zip\tTitle 26 XML (Pub. L. 119-120)\n") {
		t.Fatalf("new release link missing from v2 output:\n%s", string(outV2))
	}
}

func sha256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func TestFetchConditionalETagLastModified304AndOriginScope(t *testing.T) {
	var seenRobotsINM, seenRobotsIMS string
	var seenCrossOriginINM, seenCrossOriginIMS string
	var seenTargetINM, seenTargetIMS string

	c, _, _ := newTestClient(func(r *http.Request) (*http.Response, error) {
		switch r.URL.Host + r.URL.Path {
		case "origin.invalid/robots.txt":
			seenRobotsINM = r.Header.Get("If-None-Match")
			seenRobotsIMS = r.Header.Get("If-Modified-Since")
			return textResponse(http.StatusNotFound, "text/plain", ""), nil
		case "origin.invalid/doc":
			seenTargetINM = r.Header.Get("If-None-Match")
			seenTargetIMS = r.Header.Get("If-Modified-Since")
			if seenTargetINM == `"etag-v1"` {
				h := make(http.Header)
				h.Set("ETag", `"etag-v1-refreshed"`)
				h.Set("Last-Modified", "Thu, 03 Dec 2026 00:00:00 GMT")
				return &http.Response{
					StatusCode: http.StatusNotModified,
					Header:     h,
					Body:       io.NopCloser(strings.NewReader("")),
				}, nil
			}
			resp := textResponse(http.StatusOK, "text/html", `<a href="/a.zip">A</a>`)
			resp.Header.Set("ETag", `"etag-v1"`)
			resp.Header.Set("Last-Modified", "Wed, 02 Dec 2026 00:00:00 GMT")
			return resp, nil
		case "origin.invalid/bounce":
			return redirectResponse(http.StatusFound, "https://other.invalid/final"), nil
		case "other.invalid/robots.txt":
			return textResponse(http.StatusNotFound, "text/plain", ""), nil
		case "other.invalid/final":
			seenCrossOriginINM = r.Header.Get("If-None-Match")
			seenCrossOriginIMS = r.Header.Get("If-Modified-Since")
			return textResponse(http.StatusOK, "text/plain", "other"), nil
		case "broken304.invalid/robots.txt":
			return textResponse(http.StatusNotFound, "text/plain", ""), nil
		case "broken304.invalid/page":
			return &http.Response{
				StatusCode: http.StatusNotModified,
				Header:     make(http.Header),
				Body:       io.NopCloser(strings.NewReader("")),
			}, nil
		default:
			return textResponse(http.StatusNotFound, "text/plain", ""), nil
		}
	})

	// 1. Initial unconditional fetch captures ETag and Last-Modified.
	res1, err := c.FetchConditional(context.Background(), "https://origin.invalid/doc", 4096, "", "")
	if err != nil {
		t.Fatalf("initial FetchConditional: %v", err)
	}
	if res1.NotModified || res1.ETag != `"etag-v1"` || res1.LastModified != "Wed, 02 Dec 2026 00:00:00 GMT" {
		t.Fatalf("unexpected initial FetchResult: %+v", res1)
	}

	// 2. Conditional refetch sends If-None-Match and If-Modified-Since on target, never on robots.txt, and handles 304.
	res2, err := c.FetchConditional(context.Background(), "https://origin.invalid/doc", 4096, res1.ETag, res1.LastModified)
	if err != nil {
		t.Fatalf("conditional FetchConditional: %v", err)
	}
	if seenRobotsINM != "" || seenRobotsIMS != "" {
		t.Fatalf("validators leaked to robots.txt: INM=%q IMS=%q", seenRobotsINM, seenRobotsIMS)
	}
	if seenTargetINM != `"etag-v1"` || seenTargetIMS != "Wed, 02 Dec 2026 00:00:00 GMT" {
		t.Fatalf("expected conditional headers on target, got INM=%q IMS=%q", seenTargetINM, seenTargetIMS)
	}
	if !res2.NotModified || res2.ETag != `"etag-v1-refreshed"` || res2.LastModified != "Thu, 03 Dec 2026 00:00:00 GMT" {
		t.Fatalf("unexpected 304 FetchResult: %+v", res2)
	}

	// 3. Cross-origin redirect must NOT leak validators to the new origin.
	resCross, err := c.FetchConditional(context.Background(), "https://origin.invalid/bounce", 4096, `"secret-etag"`, "Wed, 02 Dec 2026 00:00:00 GMT")
	if err != nil {
		t.Fatalf("cross-origin redirect fetch failed: %v", err)
	}
	if resCross.NotModified || string(resCross.Body) != "other" {
		t.Fatalf("unexpected cross-origin result: %+v", resCross)
	}
	if seenCrossOriginINM != "" || seenCrossOriginIMS != "" {
		t.Fatalf("validators leaked across redirect origin: INM=%q IMS=%q", seenCrossOriginINM, seenCrossOriginIMS)
	}

	// 4. Unconditional GET receiving HTTP 304 fails closed.
	if _, err := c.FetchConditional(context.Background(), "https://broken304.invalid/page", 4096, "", ""); err == nil || !strings.Contains(err.Error(), "304") {
		t.Fatalf("expected fail-closed error on unsolicited 304, got %v", err)
	}

	// 5. ExecuteWorkerWithClient surfaces ETag/LastModified on 200 and NotModified on 304.
	w1 := ExecuteWorkerWithClient(context.Background(), c, WorkerRequest{
		Source: "https://origin.invalid/doc",
		Shape:  "links",
	})
	if w1.Error != "" || w1.NotModified || w1.ETag != `"etag-v1"` || len(w1.Files) != 1 {
		t.Fatalf("unexpected worker 200 response: %+v", w1)
	}
	w2 := ExecuteWorkerWithClient(context.Background(), c, WorkerRequest{
		Source:       "https://origin.invalid/doc",
		Shape:        "links",
		ETag:         w1.ETag,
		LastModified: w1.LastModified,
	})
	if w2.Error != "" || !w2.NotModified || w2.ETag != `"etag-v1-refreshed"` || len(w2.Files) != 0 {
		t.Fatalf("unexpected worker 304 response: %+v", w2)
	}
}

func TestFetchRobotsTTLExpiry(t *testing.T) {
	robotsHits := 0
	allow := true
	c, now, _ := newTestClient(func(r *http.Request) (*http.Response, error) {
		if r.URL.Path == "/robots.txt" {
			robotsHits++
			if allow {
				return textResponse(http.StatusOK, "text/plain", "User-agent: *\nAllow: /\n"), nil
			}
			return textResponse(http.StatusOK, "text/plain", "User-agent: *\nDisallow: /doc\n"), nil
		}
		return textResponse(http.StatusOK, "text/plain", "ok"), nil
	})
	c.RobotsTTL = 5 * time.Minute

	// 1. Initial fetch populates robots.txt cache.
	if _, _, _, err := c.Fetch(context.Background(), "https://ttl.invalid/doc", 4096); err != nil {
		t.Fatalf("initial fetch: %v", err)
	}
	if robotsHits != 1 {
		t.Fatalf("expected 1 robots.txt fetch, got %d", robotsHits)
	}

	// 2. Fetch before TTL expiry reuses cached robots.txt (even though upstream flipped to Disallow).
	allow = false
	*now = now.Add(4 * time.Minute)
	if _, _, _, err := c.Fetch(context.Background(), "https://ttl.invalid/doc", 4096); err != nil {
		t.Fatalf("cached-TTL fetch should still succeed: %v", err)
	}
	if robotsHits != 1 {
		t.Fatalf("expected cached robots.txt within TTL, got %d hits", robotsHits)
	}

	// 3. Advance clock past RobotsTTL -> must refetch robots.txt and enforce new Disallow rule.
	*now = now.Add(2 * time.Minute)
	if _, _, _, err := c.Fetch(context.Background(), "https://ttl.invalid/doc", 4096); err == nil || !strings.Contains(err.Error(), "robots.txt") {
		t.Fatalf("expected robots disallow after TTL expiry, got %v", err)
	}
	if robotsHits != 2 {
		t.Fatalf("expected robots.txt refetch after TTL expiry, got %d hits", robotsHits)
	}
}

func TestFetchConditionalHopZeroStrictAndLastModifiedOnly(t *testing.T) {
	var seenBounceFinalINM, seenBounceFinalIMS string
	var seenRetargetTargetINM, seenRetargetTargetIMS string
	var seenLMONlyINM, seenLMOnlyIMS string

	c, _, _ := newTestClient(func(r *http.Request) (*http.Response, error) {
		switch r.URL.Host + r.URL.Path {
		case "origin.invalid/robots.txt", "cdn.invalid/robots.txt", "bouncer.invalid/robots.txt":
			return textResponse(http.StatusNotFound, "text/plain", ""), nil

		// Cross-origin redirect whose final hop sends ETag + Last-Modified.
		case "origin.invalid/cdn-link":
			return redirectResponse(http.StatusFound, "https://cdn.invalid/asset"), nil
		case "cdn.invalid/asset":
			resp := textResponse(http.StatusOK, "text/plain", "cdn-body")
			resp.Header.Set("ETag", `"cdn-etag-1"`)
			resp.Header.Set("Last-Modified", "Wed, 02 Dec 2026 00:00:00 GMT")
			return resp, nil

		// A -> B -> A bounce redirect back to initialOrigin.
		case "origin.invalid/aba-start":
			return redirectResponse(http.StatusFound, "https://bouncer.invalid/hop"), nil
		case "bouncer.invalid/hop":
			return redirectResponse(http.StatusFound, "https://origin.invalid/aba-final"), nil
		case "origin.invalid/aba-final":
			seenBounceFinalINM = r.Header.Get("If-None-Match")
			seenBounceFinalIMS = r.Header.Get("If-Modified-Since")
			resp := textResponse(http.StatusOK, "text/plain", "aba-body")
			resp.Header.Set("ETag", `"aba-final-etag"`)
			resp.Header.Set("Last-Modified", "Wed, 02 Dec 2026 01:00:00 GMT")
			return resp, nil

		// Same-origin pointer redirect (/latest -> /v2.zip).
		case "origin.invalid/latest":
			return redirectResponse(http.StatusFound, "/v2.zip"), nil
		case "origin.invalid/v2.zip":
			seenRetargetTargetINM = r.Header.Get("If-None-Match")
			seenRetargetTargetIMS = r.Header.Get("If-Modified-Since")
			if seenRetargetTargetINM == `"v1-etag"` {
				return &http.Response{
					StatusCode: http.StatusNotModified,
					Header:     make(http.Header),
					Body:       io.NopCloser(strings.NewReader("")),
				}, nil
			}
			resp := textResponse(http.StatusOK, "application/zip", "zip-v2")
			resp.Header.Set("ETag", `"v2-etag"`)
			resp.Header.Set("Last-Modified", "Wed, 02 Dec 2026 02:00:00 GMT")
			return resp, nil

		// Last-Modified-only endpoint (no ETag).
		case "origin.invalid/lm-only":
			seenLMONlyINM = r.Header.Get("If-None-Match")
			seenLMOnlyIMS = r.Header.Get("If-Modified-Since")
			if seenLMOnlyIMS == "Tue, 01 Dec 2026 12:00:00 GMT" {
				return &http.Response{
					StatusCode: http.StatusNotModified,
					Header:     make(http.Header),
					Body:       io.NopCloser(strings.NewReader("")),
				}, nil
			}
			resp := textResponse(http.StatusOK, "text/plain", "lm-body")
			resp.Header.Set("Last-Modified", "Tue, 01 Dec 2026 12:00:00 GMT")
			return resp, nil

		default:
			return textResponse(http.StatusNotFound, "text/plain", ""), nil
		}
	})

	// 1. Cross-origin redirect must NOT capture destination ETag/Last-Modified.
	resCDN, err := c.FetchConditional(context.Background(), "https://origin.invalid/cdn-link", 4096, "", "")
	if err != nil {
		t.Fatalf("cross-origin redirect fetch: %v", err)
	}
	if resCDN.ETag != "" || resCDN.LastModified != "" {
		t.Fatalf("captured validators across redirect hop > 0: etag=%q lm=%q", resCDN.ETag, resCDN.LastModified)
	}

	// 2. A -> B -> A bounce back to initialOrigin must NOT send validators on hop > 0 or capture final hop validators.
	resABA, err := c.FetchConditional(context.Background(), "https://origin.invalid/aba-start", 4096, `"secret-start-etag"`, "Mon, 01 Dec 2026 00:00:00 GMT")
	if err != nil {
		t.Fatalf("A->B->A bounce fetch: %v", err)
	}
	if seenBounceFinalINM != "" || seenBounceFinalIMS != "" {
		t.Fatalf("A->B->A bounce leaked validators on hop > 0: INM=%q IMS=%q", seenBounceFinalINM, seenBounceFinalIMS)
	}
	if resABA.ETag != "" || resABA.LastModified != "" {
		t.Fatalf("A->B->A bounce captured validators on hop > 0: etag=%q lm=%q", resABA.ETag, resABA.LastModified)
	}

	// 3. Same-origin pointer retarget (/latest -> /v2.zip) must NOT send or capture validators on hop > 0.
	resRetarget, err := c.FetchConditional(context.Background(), "https://origin.invalid/latest", 4096, `"v1-etag"`, "Mon, 01 Dec 2026 00:00:00 GMT")
	if err != nil {
		t.Fatalf("same-origin pointer retarget fetch: %v", err)
	}
	if resRetarget.NotModified || string(resRetarget.Body) != "zip-v2" {
		t.Fatalf("same-origin redirect returned false 304 or wrong body: %+v", resRetarget)
	}
	if seenRetargetTargetINM != "" || seenRetargetTargetIMS != "" {
		t.Fatalf("same-origin redirect leaked validators on hop > 0: INM=%q IMS=%q", seenRetargetTargetINM, seenRetargetTargetIMS)
	}
	if resRetarget.ETag != "" || resRetarget.LastModified != "" {
		t.Fatalf("same-origin redirect captured validators on hop > 0: etag=%q lm=%q", resRetarget.ETag, resRetarget.LastModified)
	}

	// 4. Last-Modified-only conditional 304 (empty ETag) works cleanly on hop == 0.
	resLM1, err := c.FetchConditional(context.Background(), "https://origin.invalid/lm-only", 4096, "", "")
	if err != nil || resLM1.ETag != "" || resLM1.LastModified != "Tue, 01 Dec 2026 12:00:00 GMT" {
		t.Fatalf("unexpected Last-Modified-only initial fetch: res=%+v err=%v", resLM1, err)
	}
	resLM2, err := c.FetchConditional(context.Background(), "https://origin.invalid/lm-only", 4096, "", resLM1.LastModified)
	if err != nil || !resLM2.NotModified {
		t.Fatalf("expected 304 on Last-Modified-only refetch, got res=%+v err=%v", resLM2, err)
	}
	if seenLMONlyINM != "" || seenLMOnlyIMS != "Tue, 01 Dec 2026 12:00:00 GMT" {
		t.Fatalf("unexpected Last-Modified-only headers: INM=%q IMS=%q", seenLMONlyINM, seenLMOnlyIMS)
	}
}
