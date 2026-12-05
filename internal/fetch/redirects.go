package fetch

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"golang.org/x/net/html"
)

// RedirectTraceSchema identifies the canonical JSON output for opt-in redirect tracing.
const RedirectTraceSchema = "tided.redirect-trace/v1"

// RedirectHop records one observed HTTP hop without persisting cookie values or secrets.
type RedirectHop struct {
	Hop              int      `json:"hop"`
	URL              string   `json:"url"`
	Status           int      `json:"status"`
	Mechanism        string   `json:"mechanism"` // http_redirect | final_response | not_modified
	LocationRaw      string   `json:"location_raw,omitempty"`
	LocationResolved string   `json:"location_resolved,omitempty"`
	ContentType      string   `json:"content_type,omitempty"`
	SetCookieNames   []string `json:"set_cookie_names,omitempty"`
}

// MetaRefresh records a static <meta http-equiv="refresh"> declaration found in HTML.
type MetaRefresh struct {
	DelaySeconds   int    `json:"delay_seconds"`
	RawTarget      string `json:"raw_target,omitempty"`
	ResolvedTarget string `json:"resolved_target,omitempty"`
}

// RedirectTrace is the deterministic, wall-clock-free record emitted by tools=["redirect_trace"].
type RedirectTrace struct {
	Schema               string        `json:"schema"`
	InitialURL           string        `json:"initial_url"`
	FinalURL             string        `json:"final_url"`
	HopCount             int           `json:"hop_count"`
	Complete             bool          `json:"complete"`
	StopReason           string        `json:"stop_reason,omitempty"`
	Hops                 []RedirectHop `json:"hops"`
	MetaRefreshTargets   []MetaRefresh `json:"meta_refresh_targets"`
	JSRedirectIndicators []string      `json:"js_redirect_indicators"`
}

// MarshalCanonical serializes the trace as deterministic indented JSON with a trailing newline.
func (t RedirectTrace) MarshalCanonical() ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(t); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// extractCookieNames returns sorted, deduplicated cookie names from Set-Cookie headers.
// Cookie values, session tokens, and attributes are intentionally discarded.
func extractCookieNames(hdr http.Header) []string {
	if hdr == nil {
		return nil
	}
	raw := hdr.Values("Set-Cookie")
	if len(raw) == 0 {
		return nil
	}
	seen := map[string]bool{}
	var names []string
	for _, line := range raw {
		part := line
		if semi := strings.IndexByte(part, ';'); semi >= 0 {
			part = part[:semi]
		}
		if eq := strings.IndexByte(part, '='); eq > 0 {
			name := strings.TrimSpace(part[:eq])
			if name != "" && !seen[name] {
				seen[name] = true
				names = append(names, name)
			}
		}
	}
	sort.Strings(names)
	return names
}

var jsRedirectPatterns = []struct {
	label string
	re    *regexp.Regexp
}{
	{"location.replace", regexp.MustCompile(`\blocation\s*\.\s*replace\s*\(`)},
	{"location.assign", regexp.MustCompile(`\blocation\s*\.\s*assign\s*\(`)},
	{"location.href", regexp.MustCompile(`\blocation\s*\.\s*href\s*=`)},
	{"window.location", regexp.MustCompile(`\bwindow\s*\.\s*location\s*=`)},
	{"document.location", regexp.MustCompile(`\bdocument\s*\.\s*location\s*=`)},
	{"top.location", regexp.MustCompile(`\btop\s*\.\s*location\s*(?:\.\s*href\s*)?=`)},
}

// InspectHTMLRedirects statically inspects retained HTML bytes for <meta http-equiv="refresh">
// directives and inline JavaScript redirect declarations without executing code.
func InspectHTMLRedirects(body []byte, baseURL string) ([]MetaRefresh, []string) {
	doc, err := html.Parse(bytes.NewReader(body))
	if err != nil {
		return []MetaRefresh{}, []string{}
	}
	var base *url.URL
	if strings.TrimSpace(baseURL) != "" {
		if u, err := url.Parse(strings.TrimSpace(baseURL)); err == nil {
			base = u
		}
	}
	if docBase := findBaseHref(doc); docBase != "" {
		if ref, err := url.Parse(docBase); err == nil {
			if base != nil {
				res := base.ResolveReference(ref)
				if isWebScheme(res.Scheme) && res.Host != "" {
					base = res
				}
			} else if isWebScheme(ref.Scheme) && ref.Host != "" {
				base = ref
			}
		}
	}

	metas := []MetaRefresh{}
	jsSet := map[string]bool{}
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode {
			switch strings.ToLower(n.Data) {
			case "meta":
				if equiv, ok := attrValue(n, "http-equiv"); ok && strings.EqualFold(strings.TrimSpace(equiv), "refresh") {
					if content, ok := attrValue(n, "content"); ok {
						if mr, ok := parseMetaRefresh(content, base); ok {
							metas = append(metas, mr)
						}
					}
				}
			case "script":
				if _, hasSrc := attrValue(n, "src"); !hasSrc {
					dt, _ := attrValue(n, "type")
					dt = strings.ToLower(strings.TrimSpace(dt))
					if dt == "" || dt == "module" || strings.Contains(dt, "javascript") || strings.Contains(dt, "ecmascript") {
						var sb strings.Builder
						for c := n.FirstChild; c != nil; c = c.NextSibling {
							if c.Type == html.TextNode {
								sb.WriteString(c.Data)
							}
						}
						src := sb.String()
						for _, p := range jsRedirectPatterns {
							if p.re.MatchString(src) {
								jsSet[p.label] = true
							}
						}
					}
				}
				return
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(doc)

	indicators := make([]string, 0, len(jsSet))
	for k := range jsSet {
		indicators = append(indicators, k)
	}
	sort.Strings(indicators)
	return metas, indicators
}

func parseMetaRefresh(content string, base *url.URL) (MetaRefresh, bool) {
	s := strings.TrimSpace(content)
	if s == "" {
		return MetaRefresh{}, false
	}
	delayPart := s
	rest := ""
	if semi := strings.IndexByte(s, ';'); semi >= 0 {
		delayPart = strings.TrimSpace(s[:semi])
		rest = strings.TrimSpace(s[semi+1:])
	}
	delay := 0
	if delayPart != "" {
		if dot := strings.IndexByte(delayPart, '.'); dot >= 0 {
			delayPart = delayPart[:dot]
		}
		if v, err := strconv.Atoi(delayPart); err == nil && v >= 0 {
			delay = v
		}
	}
	rawTarget := ""
	if rest != "" {
		lower := strings.ToLower(rest)
		if strings.HasPrefix(lower, "url=") {
			rawTarget = strings.TrimSpace(rest[4:])
			rawTarget = strings.Trim(rawTarget, `"'`)
		}
	}
	resolved := ""
	if rawTarget != "" {
		if ref, err := url.Parse(rawTarget); err == nil {
			if ref.Scheme == "" || isWebScheme(ref.Scheme) {
				var u *url.URL
				if base != nil {
					u = base.ResolveReference(ref)
				} else {
					cp := *ref
					u = &cp
				}
				if isWebScheme(u.Scheme) && u.Host != "" {
					u.Scheme = strings.ToLower(u.Scheme)
					u.Host = strings.ToLower(u.Host)
					resolved = u.String()
				}
			}
		}
	}
	return MetaRefresh{
		DelaySeconds:   delay,
		RawTarget:      rawTarget,
		ResolvedTarget: resolved,
	}, true
}
