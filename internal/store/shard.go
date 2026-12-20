package store

import (
	"fmt"
	"hash/fnv"
	"net/url"
	"strconv"
	"strings"
)

// Shard partitions modules deterministically by normalized origin host across N worker nodes
// (e.g., N Mac minis running `tided daemon -shard 1/4` .. `4/4`). Zero value matches all modules.
type Shard struct {
	Index int // 1-based shard index (1..Total)
	Total int // total shard count (>= 1); 0 disables sharding
}

// ParseShard parses a shard specifier "i/N" (1 <= i <= N) or "" (disabled).
func ParseShard(spec string) (Shard, error) {
	s := strings.TrimSpace(spec)
	if s == "" {
		return Shard{}, nil
	}
	left, right, ok := strings.Cut(s, "/")
	if !ok {
		return Shard{}, fmt.Errorf("shard %q: want i/N (for example 1/4)", spec)
	}
	idx, err1 := strconv.Atoi(strings.TrimSpace(left))
	total, err2 := strconv.Atoi(strings.TrimSpace(right))
	if err1 != nil || err2 != nil || total < 1 || idx < 1 || idx > total {
		return Shard{}, fmt.Errorf("shard %q: want 1 <= i <= N with N >= 1", spec)
	}
	return Shard{Index: idx, Total: total}, nil
}

// Enabled reports whether shard filtering is active.
func (s Shard) Enabled() bool {
	return s.Total > 1
}

// OriginKey returns the canonical origin affinity key for module m: lowercase scheme://host[:port]
// for HTTP(S) sources (keeping every URL on the same origin pinned to one worker node for strict
// per-origin politeness, HTTP/2 pooling, and robots.txt caching), or project/name for local folders.
func OriginKey(m Module) string {
	if u, err := url.Parse(strings.TrimSpace(m.Source)); err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != "" {
		return strings.ToLower(u.Scheme) + "://" + strings.ToLower(u.Host)
	}
	return m.Project + "/" + m.Name
}

// Matches reports whether module m belongs to this shard.
func (s Shard) Matches(m Module) bool {
	if s.Total <= 1 {
		return true
	}
	h := fnv.New64a()
	_, _ = h.Write([]byte(OriginKey(m)))
	slot := int(h.Sum64()%uint64(s.Total)) + 1
	return slot == s.Index
}

// Filter returns only the modules belonging to this shard, preserving order.
func (s Shard) Filter(mods []Module) []Module {
	if !s.Enabled() {
		return mods
	}
	out := make([]Module, 0, len(mods)/s.Total+1)
	for _, m := range mods {
		if s.Matches(m) {
			out = append(out, m)
		}
	}
	return out
}
