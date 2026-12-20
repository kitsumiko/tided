// Package robots evaluates the keeper's supported robots.txt directives.
package robots

import (
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// MaxRules caps the number of Allow/Disallow rules compiled from a single robots.txt document
// to prevent CPU/memory amplification from adversarial 512 KiB wildcard files.
const MaxRules = 4096

type robotGroup struct {
	agents []string
	rules  [][2]string
	delay  time.Duration
}

type compiledRule struct {
	allow  bool
	length int
	exact  bool
	prefix string
	re     *regexp.Regexp
}

// Compiled holds a pre-parsed, pre-compiled robots.txt policy for TIDED's user-agent so repeated
// URL checks against the same origin perform zero re-parsing and zero regex recompilation.
type Compiled struct {
	rules []compiledRule
	delay time.Duration
}

// Compile parses text once and compiles the matching Allow/Disallow rules and Crawl-delay for TIDED.
func Compile(text string) *Compiled {
	var groups []robotGroup
	var group robotGroup
	directives := false
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(strings.SplitN(line, "#", 2)[0])
		key, value, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		key = strings.ToLower(strings.TrimSpace(key))
		value = strings.TrimSpace(value)
		if key == "user-agent" {
			if directives {
				groups = append(groups, group)
				group = robotGroup{}
				directives = false
			}
			group.agents = append(group.agents, strings.ToLower(value))
			continue
		}
		if len(group.agents) == 0 {
			continue
		}
		switch key {
		case "allow", "disallow":
			directives = true
			group.rules = append(group.rules, [2]string{key, value})
		case "crawl-delay":
			directives = true
			n, e := strconv.ParseFloat(value, 64)
			if e == nil && n > 0 {
				if n > 3600 {
					n = 3600
				}
				group.delay = time.Duration(n * float64(time.Second))
			}
		}
	}
	groups = append(groups, group)

	best := -1
	for _, g := range groups {
		for _, a := range g.agents {
			if a == "*" && best < 0 {
				best = 0
			}
			if a != "" && a != "*" && strings.HasPrefix("tided", a) && len(a) > best {
				best = len(a)
			}
		}
	}

	c := &Compiled{}
	for _, g := range groups {
		match := false
		for _, a := range g.agents {
			if (best == 0 && a == "*") || (best > 0 && len(a) == best && strings.HasPrefix("tided", a)) {
				match = true
				break
			}
		}
		if !match {
			continue
		}
		if g.delay > c.delay {
			c.delay = g.delay
		}
		for _, rule := range g.rules {
			if len(c.rules) >= MaxRules {
				break
			}
			if rule[1] == "" {
				continue
			}
			pat := rule[1]
			end := strings.HasSuffix(pat, "$")
			if end {
				pat = strings.TrimSuffix(pat, "$")
			}
			cr := compiledRule{
				allow:  rule[0] == "allow",
				length: len(strings.ReplaceAll(pat, "*", "")),
				exact:  end,
				prefix: pat,
			}
			if strings.Contains(pat, "*") {
				expr := "^" + strings.ReplaceAll(regexp.QuoteMeta(pat), `\*`, ".*")
				if end {
					expr += "$"
				}
				re, err := regexp.Compile(expr)
				if err != nil {
					continue
				}
				cr.re = re
			}
			c.rules = append(c.rules, cr)
		}
	}
	return c
}

// Delay returns the highest Crawl-delay directive in the compiled policy.
func (c *Compiled) Delay() time.Duration {
	if c == nil {
		return 0
	}
	return c.delay
}

// Match evaluates path and query against the pre-compiled policy.
func (c *Compiled) Match(path, query string) (bool, time.Duration) {
	if c == nil {
		return true, 0
	}
	if path == "" {
		path = "/"
	}
	target := path
	if query != "" {
		target += "?" + query
	}
	allow, longest := true, -1
	for _, r := range c.rules {
		var matched bool
		switch {
		case r.re != nil:
			matched = r.re.MatchString(target)
		case r.exact:
			matched = target == r.prefix
		default:
			matched = strings.HasPrefix(target, r.prefix)
		}
		if matched {
			if r.length > longest || (r.length == longest && r.allow) {
				longest = r.length
				allow = r.allow
			}
		}
	}
	return allow, c.delay
}

// Policy parses text and evaluates path and query in one call. For repeated checks against the same
// origin, prefer Compile(text).Match(path, query).
func Policy(text, path, query string) (bool, time.Duration) {
	return Compile(text).Match(path, query)
}

// Sitemaps extracts deduplicated, sorted HTTP(S) Sitemap URLs from a robots.txt document (RFC 9309).
// Sitemap directives apply outside User-agent groups; URLs with non-HTTP(S) schemes or embedded
// credentials are ignored.
func Sitemaps(text string) []string {
	seen := map[string]bool{}
	var out []string
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(strings.SplitN(line, "#", 2)[0])
		key, value, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		if !strings.EqualFold(strings.TrimSpace(key), "sitemap") {
			continue
		}
		raw := strings.TrimSpace(value)
		if raw == "" {
			continue
		}
		u, err := url.Parse(raw)
		if err != nil {
			continue
		}
		scheme := strings.ToLower(u.Scheme)
		if (scheme != "http" && scheme != "https") || u.Host == "" || u.User != nil {
			continue
		}
		u.Scheme = scheme
		u.Host = strings.ToLower(u.Host)
		norm := u.String()
		if !seen[norm] {
			seen[norm] = true
			out = append(out, norm)
		}
	}
	sort.Strings(out)
	return out
}
