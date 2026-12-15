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

type robotGroup struct {
	agents []string
	rules  [][2]string
	delay  time.Duration
}

func Policy(text, path, query string) (bool, time.Duration) {
	if path == "" {
		path = "/"
	}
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
	allow, longest, delay := true, -1, time.Duration(0)
	target := path
	if query != "" {
		target += "?" + query
	}
	for _, g := range groups {
		match := false
		for _, a := range g.agents {
			if (best == 0 && a == "*") || (best > 0 && len(a) == best && strings.HasPrefix("tided", a)) {
				match = true
			}
		}
		if !match {
			continue
		}
		if g.delay > delay {
			delay = g.delay
		}
		for _, rule := range g.rules {
			if rule[1] == "" {
				continue
			}
			pat := rule[1]
			end := strings.HasSuffix(pat, "$")
			if end {
				pat = strings.TrimSuffix(pat, "$")
			}
			re := "^" + strings.ReplaceAll(regexp.QuoteMeta(pat), `\*`, ".*")
			if end {
				re += "$"
			}
			if ok, _ := regexp.MatchString(re, target); ok {
				length := len(strings.ReplaceAll(pat, "*", ""))
				if length > longest || (length == longest && rule[0] == "allow") {
					longest = length
					allow = rule[0] == "allow"
				}
			}
		}
	}
	return allow, delay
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
