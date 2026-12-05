package pagecomp

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"sort"
	"strings"

	"golang.org/x/net/html"
)

type rawSpan struct {
	start int
	end   int
}

type tokenIndex struct {
	body         []byte
	startTags    map[string][]rawSpan
	startCursors map[string]int
	endTags      map[string][]rawSpan
	textSpans    map[string][]rawSpan
	textCursors  map[string]int
	tokens       int
	limitHit     bool
}

func scanRawTokens(ctx context.Context, body []byte, maxTokens int) (*tokenIndex, error) {
	idx := &tokenIndex{
		body:         body,
		startTags:    make(map[string][]rawSpan),
		startCursors: make(map[string]int),
		endTags:      make(map[string][]rawSpan),
		textSpans:    make(map[string][]rawSpan),
		textCursors:  make(map[string]int),
	}
	z := html.NewTokenizer(bytes.NewReader(body))
	offset := 0
	for {
		if idx.tokens&255 == 0 {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
		}
		if idx.tokens >= maxTokens {
			idx.limitHit = true
			break
		}
		tt := z.Next()
		raw := z.Raw()
		if tt == html.ErrorToken {
			if z.Err() == io.EOF {
				break
			}
			// Non-EOF tokenizer errors stop scanning cleanly; html.Parse still builds what it can.
			break
		}
		idx.tokens++
		start, end := locateRaw(body, offset, raw)
		if end > offset {
			offset = end
		}
		if start < 0 {
			continue
		}
		rs := rawSpan{start: start, end: end}
		switch tt {
		case html.StartTagToken, html.SelfClosingTagToken:
			tok := z.Token()
			key := canonicalTagKey(strings.ToLower(tok.Data), tok.Attr)
			idx.startTags[key] = append(idx.startTags[key], rs)
		case html.EndTagToken:
			tok := z.Token()
			name := strings.ToLower(tok.Data)
			idx.endTags[name] = append(idx.endTags[name], rs)
		case html.TextToken:
			tok := z.Token()
			norm := normalizeLineEndings(tok.Data)
			idx.textSpans[norm] = append(idx.textSpans[norm], rs)
		}
	}
	return idx, nil
}

func locateRaw(body []byte, offset int, raw []byte) (int, int) {
	if len(raw) == 0 {
		return -1, offset
	}
	if offset+len(raw) <= len(body) && bytes.Equal(body[offset:offset+len(raw)], raw) {
		return offset, offset + len(raw)
	}
	if offset < len(body) {
		if rel := bytes.Index(body[offset:], raw); rel >= 0 {
			s := offset + rel
			return s, s + len(raw)
		}
	}
	return -1, offset
}

func normalizeLineEndings(s string) string {
	if !strings.ContainsRune(s, '\r') {
		return s
	}
	s = strings.ReplaceAll(s, "\r\n", "\n")
	return strings.ReplaceAll(s, "\r", "\n")
}

func canonicalTagKey(tag string, attrs []html.Attribute) string {
	if len(attrs) == 0 {
		return tag + ":[]"
	}
	// Deduplicate attributes keeping first occurrence per HTML5 spec (matching html.Parse).
	seen := make(map[string]bool, len(attrs))
	clean := make([][2]string, 0, len(attrs))
	for _, a := range attrs {
		k := strings.ToLower(a.Key)
		if a.Namespace != "" {
			k = a.Namespace + ":" + k
		}
		if seen[k] {
			continue
		}
		seen[k] = true
		clean = append(clean, [2]string{k, normalizeLineEndings(a.Val)})
	}
	sort.Slice(clean, func(i, j int) bool {
		if clean[i][0] != clean[j][0] {
			return clean[i][0] < clean[j][0]
		}
		return clean[i][1] < clean[j][1]
	})
	b, _ := json.Marshal(clean)
	return tag + ":" + string(b)
}

func (idx *tokenIndex) makeSpan(rs rawSpan, precision string, candidates int) *Span {
	sp := &Span{
		ByteStart: rs.start,
		ByteEnd:   rs.end,
		SHA256:    sha256Hex(idx.body[rs.start:rs.end]),
		Precision: precision,
	}
	if candidates > 1 {
		sp.CandidateCount = candidates
	}
	return sp
}

// matchStartTag aligns a parsed element node with the next unconsumed raw start token.
// Returns (span, matched, inferredRepair). When matched is false, the element was either
// implicitly inserted by the HTML5 tree builder (e.g., <html>, <head>, <body>, <tbody>)
// or synthesized by tree-builder error recovery (e.g., adoption-agency formatting split).
func (idx *tokenIndex) matchStartTag(tag string, attrs []html.Attribute) (*Span, bool) {
	key := canonicalTagKey(tag, attrs)
	list := idx.startTags[key]
	cur := idx.startCursors[key]
	if cur >= len(list) {
		return nil, false
	}
	rs := list[cur]
	idx.startCursors[key] = cur + 1
	if len(list) == 1 {
		return idx.makeSpan(rs, PrecisionExactToken, 1), true
	}
	return idx.makeSpan(rs, PrecisionMultiplePossibleTokens, len(list)), true
}

// matchText aligns a parsed TextNode with its raw text token span.
// Also handles leading-newline stripping performed by HTML5 inside <pre>/<textarea>
// and raw inner ranges inside <noscript> elements.
func (idx *tokenIndex) matchText(text string, parentTag string, parentSpan *Span) *Span {
	norm := normalizeLineEndings(text)
	if sp := idx.consumeTextKey(norm); sp != nil {
		return sp
	}
	// HTML5 strips a single leading newline after <pre>, <textarea>, or <listing>.
	if parentTag == "pre" || parentTag == "textarea" || parentTag == "listing" {
		if sp := idx.consumeTextKey("\n" + norm); sp != nil {
			return sp
		}
	}
	// <noscript> is tokenized as HTML tags by html.NewTokenizer but treated as raw text
	// by html.Parse (scripting enabled). Recover the exact slice between <noscript...> and </noscript>.
	if parentTag == "noscript" && parentSpan != nil {
		for _, et := range idx.endTags["noscript"] {
			if et.start >= parentSpan.ByteEnd {
				rs := rawSpan{start: parentSpan.ByteEnd, end: et.start}
				if rs.end >= rs.start && rs.end <= len(idx.body) {
					return idx.makeSpan(rs, PrecisionExactToken, 1)
				}
				break
			}
		}
	}
	if parentSpan != nil {
		return &Span{
			ByteStart: parentSpan.ByteStart,
			ByteEnd:   parentSpan.ByteEnd,
			SHA256:    parentSpan.SHA256,
			Precision: PrecisionEnclosingFallback,
		}
	}
	return nil
}

func (idx *tokenIndex) consumeTextKey(key string) *Span {
	list := idx.textSpans[key]
	cur := idx.textCursors[key]
	if cur >= len(list) {
		return nil
	}
	rs := list[cur]
	idx.textCursors[key] = cur + 1
	if len(list) == 1 {
		return idx.makeSpan(rs, PrecisionExactToken, 1)
	}
	return idx.makeSpan(rs, PrecisionMultiplePossibleTokens, len(list))
}
