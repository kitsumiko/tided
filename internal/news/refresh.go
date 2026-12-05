package news

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"
)

// Refresh returns a complete bounded snapshot, or an error without replacing previous evidence.
// The caller serializes writers and persists the resulting files through the keeper.
func Refresh(ctx context.Context, source string, config Config, maxBytes int, previous []File) ([]File, error) {
	f, err := newFetcher(source, config, maxBytes)
	if err != nil {
		return nil, err
	}
	defer f.client.CloseIdleConnections()
	ctx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()
	return refresh(ctx, source, config.Defaults(), previous, f)
}

func refresh(ctx context.Context, source string, c Config, previous []File, f *fetcher) ([]File, error) {
	files := map[string]File{}
	total := 0
	for _, file := range previous {
		total += len(file.Content)
		if total > MaxSnapshotBytes {
			return nil, fmt.Errorf("news previous snapshot exceeds limit")
		}
		if _, ok := files[file.Path]; ok {
			return nil, fmt.Errorf("news duplicate stored path")
		}
		files[file.Path] = file
	}
	state := Snapshot{Schema: Schema, Source: source, Limits: c, Items: []Item{}}
	if len(previous) > 0 {
		index, ok := files["index"]
		if !ok {
			return nil, fmt.Errorf("news snapshot has no index")
		}
		if err := json.Unmarshal(index.Content, &state); err != nil {
			return nil, fmt.Errorf("news invalid stored index: %w", err)
		}
		if state.Schema != Schema || state.Source != source {
			return nil, fmt.Errorf("news stored schema/source mismatch")
		}
	}
	state.Limits = c
	state.Skipped = nil
	known := map[string]Item{}
	for _, item := range state.Items {
		if item.ID == "" || len(item.Revisions) == 0 {
			return nil, fmt.Errorf("news invalid stored item")
		}
		item.Selected = false
		known[item.ID] = item
	}
	discovery, err := f.get(ctx, source)
	if err != nil {
		return nil, err
	}
	direct := strings.Contains(discovery.MIME, "html")
	var candidates []candidate
	if direct {
		u, _ := webURL(source)
		candidates = []candidate{{ID: u.String(), URL: u.String(), IdentityMethod: "url"}}
	} else {
		candidates, err = parseFeed(discovery.Body, discovery.URL)
		if err != nil {
			return nil, err
		}
	}
	seen := map[string]string{}
	count := 0
	skip := func(link, reason string) {
		if len(state.Skipped) < 25 {
			state.Skipped = append(state.Skipped, Skipped{link, reason})
		}
	}
	captureFile := func(cap capture) string {
		path := "captures/" + digest(cap.Body) + ".raw"
		files[path] = File{Path: path, Content: cap.Body, MIMEType: cap.MIME}
		return path
	}
	for _, candidate := range candidates {
		if candidate.URL == "" || candidate.ID == "" {
			skip(candidate.URL, "missing article URL or identity")
			continue
		}
		if _, e := f.allowed(candidate.URL); e != nil {
			skip(candidate.URL, "outside configured origins or invalid URL")
			continue
		}
		if prior, ok := seen[candidate.ID]; ok {
			if prior != candidate.URL {
				return nil, fmt.Errorf("news feed contains conflicting URLs for one publisher ID")
			}
			continue
		}
		seen[candidate.ID] = candidate.URL
		if count >= c.MaxItems {
			skip(candidate.URL, "max_items")
			continue
		}
		count++
		id := digest([]byte(source + "\x00" + candidate.ID))
		item, existed := known[id]
		articleCapture := discovery
		if !direct {
			articleCapture, err = f.get(ctx, candidate.URL)
			if err != nil {
				return nil, fmt.Errorf("news article %s: %w", id[:12], err)
			}
		}
		if !strings.Contains(articleCapture.MIME, "html") {
			return nil, fmt.Errorf("news article %s is not HTML", id[:12])
		}
		a, err := parseArticle(articleCapture.Body, articleCapture.URL, c.ArticleSelector)
		if err != nil {
			return nil, fmt.Errorf("news article %s: %w", id[:12], err)
		}
		if a.Title == "" {
			a.Title = candidate.Title
		}
		if a.Author == "" {
			a.Author = candidate.Author
		}
		dateSources := map[string]string{}
		if a.Published != "" {
			dateSources["published"] = "article:published_time"
		} else if candidate.Published != "" {
			a.Published = candidate.Published
			dateSources["published"] = "feed"
		}
		if a.Updated != "" {
			dateSources["publisher_updated"] = "article:modified_time"
		} else if candidate.Updated != "" {
			a.Updated = candidate.Updated
			dateSources["publisher_updated"] = "feed"
		}
		semantic := struct {
			Article                     article
			URL, ObservedURL, Extractor string
			DateSources                 map[string]string
		}{
			a, candidate.URL, articleCapture.URL, "html-v1:" + c.ArticleSelector, dateSources,
		}
		hash := digest(jsonBytes(semantic))
		if !existed || item.ContentSHA256 != hash {
			state.Sequence++
			revisionID := fmt.Sprintf("%012d-%s", state.Sequence, hash[:12])
			revisionPath := "items/" + id + "/revisions/" + revisionID + ".json"
			old := ""
			if len(item.Revisions) > 0 {
				old = item.Revisions[0]
			}
			revision := Revision{
				Schema: Schema, ItemID: id, RevisionID: revisionID, PreviousRevision: old, Sequence: state.Sequence,
				ObservedAt:   time.Now().UTC().Format(time.RFC3339Nano),
				RequestedURL: candidate.URL, ObservedURL: articleCapture.URL, CanonicalURL: a.Canonical, Redirects: articleCapture.Redirects,
				Title: a.Title, Author: a.Author, Published: a.Published, Updated: a.Updated, DateSources: dateSources,
				Text: a.Text, Extractor: "html-v1:" + c.ArticleSelector, ContentSHA256: hash,
				ArticleCapture: captureFile(articleCapture), DiscoveryCapture: captureFile(discovery),
			}
			files[revisionPath] = File{Path: revisionPath, Content: jsonBytes(revision), MIMEType: "application/json"}
			item.Revisions = append([]string{revisionPath}, item.Revisions...)
			item.ID, item.PublisherID, item.IdentityMethod = id, candidate.ID, candidate.IdentityMethod
			item.Sequence, item.ContentSHA256 = state.Sequence, hash
			item.URL, item.Title, item.Published, item.Updated = candidate.URL, a.Title, a.Published, a.Updated
		}
		item.Selected = true
		known[id] = item
	}
	if len(candidates) > 0 && count == 0 {
		return nil, fmt.Errorf("news input has no usable article URLs within configured origins")
	}
	// Track the greatest removed sequence. Consumers behind this boundary must
	// rescan the bounded inventory instead of assuming a complete change stream.
	forget := func(paths []string) error {
		for _, path := range paths {
			file, ok := files[path]
			if !ok {
				return fmt.Errorf("news revision evidence missing")
			}
			var r Revision
			if e := json.Unmarshal(file.Content, &r); e != nil || r.Schema != Schema {
				return fmt.Errorf("news revision evidence invalid")
			}
			state.PrunedThrough = max(state.PrunedThrough, r.Sequence)
		}
		return nil
	}
	state.Items = nil
	for _, item := range known {
		if len(item.Revisions) > c.MaxRevisions {
			if err := forget(item.Revisions[c.MaxRevisions:]); err != nil {
				return nil, err
			}
			item.Revisions = item.Revisions[:c.MaxRevisions]
		}
		state.Items = append(state.Items, item)
	}
	sort.Slice(state.Items, func(i, j int) bool {
		// Keep current selections first; then the most recently changed retained items.
		if state.Items[i].Selected != state.Items[j].Selected {
			return state.Items[i].Selected
		}
		if state.Items[i].Sequence != state.Items[j].Sequence {
			return state.Items[i].Sequence > state.Items[j].Sequence
		}
		return state.Items[i].ID < state.Items[j].ID
	})
	if len(state.Items) > c.MaxRetainedItems {
		for _, item := range state.Items[c.MaxRetainedItems:] {
			if err := forget(item.Revisions); err != nil {
				return nil, err
			}
		}
		state.Items = state.Items[:c.MaxRetainedItems]
	}
	if state.Items == nil {
		state.Items = []Item{}
	}
	keep := map[string]bool{"index": true}
	for _, item := range state.Items {
		for _, path := range item.Revisions {
			file, ok := files[path]
			if !ok {
				return nil, fmt.Errorf("news revision evidence missing")
			}
			var r Revision
			if e := json.Unmarshal(file.Content, &r); e != nil || r.Schema != Schema || r.ItemID != item.ID {
				return nil, fmt.Errorf("news revision evidence invalid")
			}
			keep[path] = true
			for _, capturePath := range []string{r.ArticleCapture, r.DiscoveryCapture} {
				raw, ok := files[capturePath]
				if !ok || capturePath != "captures/"+digest(raw.Content)+".raw" {
					return nil, fmt.Errorf("news raw evidence missing or corrupt")
				}
				keep[capturePath] = true
			}
		}
	}
	files["index"] = File{Path: "index", Content: jsonBytes(state), MIMEType: "application/json"}
	paths := make([]string, 0, len(keep))
	for path := range keep {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	out := make([]File, 0, len(paths))
	total = 0
	for _, path := range paths {
		file := files[path]
		total += len(file.Content)
		if total > MaxSnapshotBytes {
			return nil, fmt.Errorf("news snapshot exceeds 32 MiB; reduce retention or source size")
		}
		out = append(out, file)
	}
	return out, nil
}
