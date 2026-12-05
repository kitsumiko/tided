package pagecomp

import (
	"context"
	"sort"
	"strings"
)

type jsTokKind int

const (
	jsTokIdent jsTokKind = iota
	jsTokString
	jsTokTemplate
	jsTokPunct
)

type jsToken struct {
	kind jsTokKind
	val  string
	raw  string
}

var jsControlKeywords = map[string]bool{
	"if": true, "for": true, "while": true, "switch": true, "catch": true,
	"with": true, "function": true, "return": true, "typeof": true, "void": true,
	"delete": true, "throw": true, "new": true, "await": true, "yield": true,
	"case": true, "else": true, "do": true, "try": true, "class": true,
	"const": true, "let": true, "var": true, "in": true, "of": true,
	"instanceof": true, "super": true, "import": true, "export": true,
}

// AnalyzeScriptSyntax performs a bounded, non-executing static lexical scan of saved JavaScript
// source bytes. It never evaluates script code or performs network requests.
func AnalyzeScriptSyntax(ctx context.Context, src []byte, maxBytes int) (*ScriptSyntax, error) {
	if maxBytes <= 0 {
		maxBytes = DefaultBudgets().MaxScriptBytes
	}
	truncated := false
	buf := src
	if len(buf) > maxBytes {
		buf = buf[:maxBytes]
		truncated = true
	}

	var tokens []jsToken
	importsSet := map[string]struct{}{}
	urlsSet := map[string]struct{}{}
	callsSet := map[string]struct{}{}
	hasComputed := false

	const maxJSTokens = 32768
	i := 0
	n := len(buf)
	for i < n {
		if len(tokens)&255 == 0 {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
		}
		if len(tokens) >= maxJSTokens {
			truncated = true
			break
		}
		ch := buf[i]
		// Whitespace
		if ch == ' ' || ch == '\t' || ch == '\n' || ch == '\r' || ch == '\f' || ch == '\v' {
			i++
			continue
		}
		// Line comment
		if ch == '/' && i+1 < n && buf[i+1] == '/' {
			i += 2
			for i < n && buf[i] != '\n' && buf[i] != '\r' {
				i++
			}
			continue
		}
		// Block comment
		if ch == '/' && i+1 < n && buf[i+1] == '*' {
			i += 2
			for i+1 < n && !(buf[i] == '*' && buf[i+1] == '/') {
				i++
			}
			if i+1 < n {
				i += 2
			} else {
				i = n
			}
			continue
		}
		// HTML-style comment start inside script (<!--)
		if ch == '<' && i+3 < n && string(buf[i:i+4]) == "<!--" {
			i += 4
			for i < n && buf[i] != '\n' && buf[i] != '\r' {
				i++
			}
			continue
		}
		// String literal
		if ch == '\'' || ch == '"' {
			val, next := scanJSString(buf, i, ch)
			i = next
			tokens = append(tokens, jsToken{kind: jsTokString, val: val})
			recordLiteralURL(val, urlsSet)
			continue
		}
		// Template literal
		if ch == '`' {
			val, computed, next := scanJSTemplate(buf, i)
			i = next
			if computed {
				hasComputed = true
			}
			tokens = append(tokens, jsToken{kind: jsTokTemplate, val: val})
			if !computed {
				recordLiteralURL(val, urlsSet)
			}
			continue
		}
		// Regex literal heuristic: '/' after start, punctuator other than ')' or ']', or keyword
		if ch == '/' && canStartRegex(tokens) {
			next, ok := skipJSRegex(buf, i)
			if ok {
				i = next
				tokens = append(tokens, jsToken{kind: jsTokPunct, val: "/re/"})
				continue
			}
		}
		// Identifier
		if isJSIdentStart(ch) {
			start := i
			i++
			for i < n && isJSIdentPart(buf[i]) {
				i++
			}
			ident := string(buf[start:i])
			tokens = append(tokens, jsToken{kind: jsTokIdent, val: ident})
			continue
		}
		// Number literal (skip cleanly)
		if ch >= '0' && ch <= '9' {
			start := i
			i++
			for i < n && (isJSIdentPart(buf[i]) || buf[i] == '.') {
				i++
			}
			tokens = append(tokens, jsToken{kind: jsTokPunct, val: string(buf[start:i])})
			continue
		}
		// Punctuator
		tokens = append(tokens, jsToken{kind: jsTokPunct, val: string(ch)})
		i++
	}

	// Pass over lexical token sequence to extract static imports, calls, and computed-ref signals.
	for k := 0; k < len(tokens); k++ {
		tok := tokens[k]
		if tok.kind == jsTokIdent && tok.val == "import" {
			// Dynamic import(...)
			if k+1 < len(tokens) && tokens[k+1].kind == jsTokPunct && tokens[k+1].val == "(" {
				if k+2 < len(tokens) {
					arg := tokens[k+2]
					if arg.kind == jsTokString && k+3 < len(tokens) && tokens[k+3].val == ")" {
						if arg.val != "" {
							importsSet[arg.val] = struct{}{}
						}
					} else {
						hasComputed = true
					}
				}
				continue
			}
			// Side-effect import "spec"
			if k+1 < len(tokens) && tokens[k+1].kind == jsTokString {
				if tokens[k+1].val != "" {
					importsSet[tokens[k+1].val] = struct{}{}
				}
				continue
			}
			// import ... from "spec" (bounded lookahead)
			for j := k + 1; j < len(tokens) && j < k+32; j++ {
				if tokens[j].kind == jsTokPunct && tokens[j].val == ";" {
					break
				}
				if tokens[j].kind == jsTokIdent && tokens[j].val == "from" && j+1 < len(tokens) && tokens[j+1].kind == jsTokString {
					if tokens[j+1].val != "" {
						importsSet[tokens[j+1].val] = struct{}{}
					}
					break
				}
			}
			continue
		}

		// export ... from "spec"
		if tok.kind == jsTokIdent && tok.val == "export" {
			for j := k + 1; j < len(tokens) && j < k+32; j++ {
				if tokens[j].kind == jsTokPunct && tokens[j].val == ";" {
					break
				}
				if tokens[j].kind == jsTokIdent && tokens[j].val == "from" && j+1 < len(tokens) && tokens[j+1].kind == jsTokString {
					if tokens[j+1].val != "" {
						importsSet[tokens[j+1].val] = struct{}{}
					}
					break
				}
			}
			continue
		}

		// Computed property access obj[non-literal]
		if tok.kind == jsTokPunct && tok.val == "[" && k > 0 && tokens[k-1].kind == jsTokIdent {
			if k+1 < len(tokens) && tokens[k+1].kind != jsTokString && tokens[k+1].kind != jsTokPunct {
				hasComputed = true
			}
		}

		// Call expression: ident(...) or a.b.c(...)
		if tok.kind == jsTokPunct && tok.val == "(" && k > 0 && tokens[k-1].kind == jsTokIdent {
			callee := tokens[k-1].val
			if jsControlKeywords[callee] {
				continue
			}
			// Do not record function declarations (`function foo(`) as calls.
			if k >= 2 && tokens[k-2].kind == jsTokIdent && tokens[k-2].val == "function" {
				continue
			}
			// Walk back over dotted chain (up to 4 segments).
			parts := []string{callee}
			pos := k - 1
			for segs := 0; segs < 3 && pos >= 2; segs++ {
				if tokens[pos-1].kind == jsTokPunct && tokens[pos-1].val == "." && tokens[pos-2].kind == jsTokIdent {
					parts = append([]string{tokens[pos-2].val}, parts...)
					pos -= 2
				} else {
					break
				}
			}
			name := strings.Join(parts, ".")
			if len(callsSet) < 128 {
				callsSet[name] = struct{}{}
			}
			if callee == "eval" || callee == "Function" {
				hasComputed = true
			}
			// Check whether first argument uses string concatenation or identifier in network/loader calls.
			if k+1 < len(tokens) && (callee == "fetch" || callee == "require" || callee == "open") {
				if tokens[k+1].kind == jsTokIdent || tokens[k+1].kind == jsTokTemplate ||
					(k+2 < len(tokens) && tokens[k+1].kind == jsTokString && tokens[k+2].val == "+") {
					hasComputed = true
				}
			}
		}
	}

	status := CoverageComplete
	if truncated {
		status = CoveragePartial
	}
	return &ScriptSyntax{
		Status:          status,
		Imports:         sortedKeys(importsSet, 128),
		LiteralURLs:     sortedKeys(urlsSet, 128),
		CallNames:       sortedKeys(callsSet, 128),
		HasComputedRefs: hasComputed,
		Truncated:       truncated,
	}, nil
}

func scanJSString(buf []byte, start int, quote byte) (string, int) {
	var b strings.Builder
	i := start + 1
	n := len(buf)
	for i < n {
		ch := buf[i]
		if ch == '\\' && i+1 < n {
			next := buf[i+1]
			switch next {
			case 'n':
				b.WriteByte('\n')
			case 'r':
				b.WriteByte('\r')
			case 't':
				b.WriteByte('\t')
			default:
				b.WriteByte(next)
			}
			i += 2
			continue
		}
		if ch == quote {
			return b.String(), i + 1
		}
		if ch == '\n' || ch == '\r' {
			return b.String(), i + 1
		}
		if b.Len() < 2048 {
			b.WriteByte(ch)
		}
		i++
	}
	return b.String(), n
}

func scanJSTemplate(buf []byte, start int) (string, bool, int) {
	var b strings.Builder
	computed := false
	i := start + 1
	n := len(buf)
	for i < n {
		ch := buf[i]
		if ch == '\\' && i+1 < n {
			if b.Len() < 2048 {
				b.WriteByte(buf[i+1])
			}
			i += 2
			continue
		}
		if ch == '$' && i+1 < n && buf[i+1] == '{' {
			computed = true
			i += 2
			depth := 1
			for i < n && depth > 0 {
				if buf[i] == '{' {
					depth++
				} else if buf[i] == '}' {
					depth--
				}
				i++
			}
			continue
		}
		if ch == '`' {
			return b.String(), computed, i + 1
		}
		if b.Len() < 2048 {
			b.WriteByte(ch)
		}
		i++
	}
	return b.String(), computed, n
}

func canStartRegex(tokens []jsToken) bool {
	if len(tokens) == 0 {
		return true
	}
	prev := tokens[len(tokens)-1]
	if prev.kind == jsTokIdent {
		return prev.val == "return" || prev.val == "case" || prev.val == "throw" || prev.val == "typeof"
	}
	if prev.kind == jsTokPunct {
		switch prev.val {
		case "(", "[", "{", ",", ";", ":", "=", "!", "&", "|", "?", "+", "-", "*", "%", "^", "~", "<", ">":
			return true
		}
	}
	return false
}

func skipJSRegex(buf []byte, start int) (int, bool) {
	i := start + 1
	n := len(buf)
	inClass := false
	for i < n {
		ch := buf[i]
		if ch == '\n' || ch == '\r' {
			return start + 1, false
		}
		if ch == '\\' && i+1 < n {
			i += 2
			continue
		}
		if ch == '[' {
			inClass = true
		} else if ch == ']' {
			inClass = false
		} else if ch == '/' && !inClass {
			i++
			for i < n && ((buf[i] >= 'a' && buf[i] <= 'z') || (buf[i] >= 'A' && buf[i] <= 'Z')) {
				i++
			}
			return i, true
		}
		i++
	}
	return start + 1, false
}

func isJSIdentStart(ch byte) bool {
	return (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') || ch == '_' || ch == '$'
}

func isJSIdentPart(ch byte) bool {
	return isJSIdentStart(ch) || (ch >= '0' && ch <= '9')
}

func recordLiteralURL(s string, set map[string]struct{}) {
	trimmed := strings.TrimSpace(s)
	lower := strings.ToLower(trimmed)
	if (strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://")) && len(trimmed) <= 2048 {
		if !strings.ContainsAny(trimmed, " \t\r\n") && len(set) < 128 {
			set[trimmed] = struct{}{}
		}
	}
}

func sortedKeys(set map[string]struct{}, limit int) []string {
	if len(set) == 0 {
		return nil
	}
	out := make([]string, 0, len(set))
	for k := range set {
		out = append(out, k)
	}
	sort.Strings(out)
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out
}
