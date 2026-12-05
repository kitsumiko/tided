// Package news maintains bounded publisher items and evidence for the keeper.
// It does not summarize, rank, assign urgency or publish messages.
package news

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"time"
)

const Schema = "tided.news/v1"
const MaxSnapshotBytes = 32 << 20
const MaxBodyBytes = 2 << 20
const MaxTextBytes = 128 << 10

type Config struct {
	MaxItems         int      `json:"max_items,omitempty" toml:"max_items"`
	MaxRetainedItems int      `json:"max_retained_items,omitempty" toml:"max_retained_items"`
	MaxRevisions     int      `json:"max_revisions,omitempty" toml:"max_revisions"`
	AllowedOrigins   []string `json:"allowed_origins,omitempty" toml:"allowed_origins"`
	ArticleSelector  string   `json:"article_selector,omitempty" toml:"article_selector"`
	MinInterval      string   `json:"min_interval,omitempty" toml:"min_interval"`
}

func (c Config) Defaults() Config {
	if c.MaxItems == 0 {
		c.MaxItems = 5
	}
	if c.MaxRetainedItems == 0 {
		c.MaxRetainedItems = 20
	}
	if c.MaxRevisions == 0 {
		c.MaxRevisions = 3
	}
	if c.MinInterval == "" {
		c.MinInterval = "1s"
	}
	return c
}

func (c Config) Validate(source string) error {
	c = c.Defaults()
	if _, err := webURL(source); err != nil {
		return err
	}
	if c.MaxItems < 1 || c.MaxItems > 25 || c.MaxRetainedItems < c.MaxItems || c.MaxRetainedItems > 100 || c.MaxRevisions < 1 || c.MaxRevisions > 10 {
		return fmt.Errorf("news limits: max_items 1..25, max_retained_items max_items..100, max_revisions 1..10")
	}
	d, err := time.ParseDuration(c.MinInterval)
	if err != nil || d < time.Millisecond || d > time.Minute {
		return fmt.Errorf("news min_interval must be 1ms..1m")
	}
	if s := c.ArticleSelector; s != "" && s != "article" && s != "main" && (!strings.HasPrefix(s, "#") || len(s) < 2 || strings.ContainsAny(s, " \t\r\n")) {
		return fmt.Errorf("news article_selector must be article, main or #element-id")
	}
	for _, raw := range c.AllowedOrigins {
		u, err := webURL(raw)
		if err != nil || (u.Path != "" && u.Path != "/") || u.RawQuery != "" {
			return fmt.Errorf("news allowed_origins needs exact http(s) origins")
		}
	}
	return nil
}

type File struct {
	Path     string
	Content  []byte
	MIMEType string
}
type Snapshot struct {
	Schema        string    `json:"schema"`
	Source        string    `json:"source"`
	Sequence      uint64    `json:"sequence"`
	PrunedThrough uint64    `json:"pruned_through"`
	Items         []Item    `json:"items"`
	Skipped       []Skipped `json:"skipped,omitempty"`
	Limits        Config    `json:"limits"`
}
type Skipped struct {
	URL    string `json:"url"`
	Reason string `json:"reason"`
}
type Item struct {
	ID             string   `json:"id"`
	PublisherID    string   `json:"publisher_id"`
	IdentityMethod string   `json:"identity_method"`
	URL            string   `json:"url"`
	Title          string   `json:"title"`
	Published      string   `json:"published,omitempty"`
	Updated        string   `json:"publisher_updated,omitempty"`
	Selected       bool     `json:"selected_this_refresh"`
	Sequence       uint64   `json:"sequence"`
	ContentSHA256  string   `json:"content_sha256"`
	Revisions      []string `json:"revisions"`
}
type Revision struct {
	Schema           string            `json:"schema"`
	ItemID           string            `json:"item_id"`
	RevisionID       string            `json:"revision_id"`
	PreviousRevision string            `json:"previous_revision,omitempty"`
	Sequence         uint64            `json:"sequence"`
	ObservedAt       string            `json:"observed_at"`
	RequestedURL     string            `json:"requested_url"`
	ObservedURL      string            `json:"observed_url"`
	CanonicalURL     string            `json:"publisher_canonical_url,omitempty"`
	Redirects        []string          `json:"redirects,omitempty"`
	Title            string            `json:"title"`
	Published        string            `json:"published,omitempty"`
	Updated          string            `json:"publisher_updated,omitempty"`
	DateSources      map[string]string `json:"date_sources,omitempty"`
	Author           string            `json:"author,omitempty"`
	Text             string            `json:"text"`
	Extractor        string            `json:"extractor"`
	ContentSHA256    string            `json:"content_sha256"`
	ArticleCapture   string            `json:"article_capture"`
	DiscoveryCapture string            `json:"discovery_capture"`
}

func digest(b []byte) string { s := sha256.Sum256(b); return hex.EncodeToString(s[:]) }
func jsonBytes(v any) []byte { b, _ := json.MarshalIndent(v, "", "  "); return append(b, '\n') }
func webURL(raw string) (*url.URL, error) {
	u, err := url.Parse(raw)
	if err != nil || u == nil || (u.Scheme != "https" && u.Scheme != "http") || u.Hostname() == "" || u.User != nil || u.Opaque != "" {
		return nil, fmt.Errorf("news source must be an absolute http(s) URL without credentials")
	}
	u.Fragment = ""
	return u, nil
}
func origin(u *url.URL) string { return strings.ToLower(u.Scheme + "://" + u.Host) }
