package upkeep

import (
	"errors"
	"fmt"
	stdhtml "html"
	"net/url"
	"regexp"
	"strings"

	"golang.org/x/net/html"
)

var whitespace = regexp.MustCompile(`\s+`)
var blankLines = regexp.MustCompile(`\n{3,}`)

// Article extracts readable evidence, never executing source HTML. There must be one article.
func Article(body []byte, origin string) ([]byte, error) {
	if len(body) > maxBody {
		return nil, errors.New("response exceeds source size limit")
	}
	doc, err := html.Parse(strings.NewReader(string(body)))
	if err != nil {
		return nil, err
	}
	var articles []*html.Node
	var visit func(*html.Node)
	visit = func(n *html.Node) {
		if n.Type == html.ElementNode && n.Data == "article" {
			articles = append(articles, n)
			return
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			visit(c)
		}
	}
	visit(doc)
	if len(articles) != 1 {
		return nil, fmt.Errorf("expected one article, found %d; source retained unchanged", len(articles))
	}
	base, err := url.Parse(origin)
	if err != nil {
		return nil, err
	}
	var render func(*html.Node) string
	children := func(n *html.Node) string {
		var b strings.Builder
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			b.WriteString(render(c))
		}
		return b.String()
	}
	render = func(n *html.Node) string {
		if n.Type == html.TextNode {
			return strings.NewReplacer("\\", "\\\\", "[", "\\[", "]", "\\]", "*", "\\*", "_", "\\_", "<", "&lt;", ">", "&gt;").Replace(whitespace.ReplaceAllString(n.Data, " "))
		}
		if n.Type != html.ElementNode {
			return children(n)
		}
		switch n.Data {
		case "script", "style", "noscript", "iframe", "svg", "button", "form", "input", "audio", "video", "source":
			return ""
		}
		attrs := map[string]string{}
		for _, a := range n.Attr {
			attrs[a.Key] = a.Val
		}
		if strings.Contains(attrs["class"], "short-reference") {
			return ""
		}
		t := children(n)
		anchor := ""
		if id := attrs["id"]; id != "" && len(id) < 200 {
			anchor = "<a id=\"" + stdhtml.EscapeString(id) + "\"></a>"
		}
		switch n.Data {
		case "h1", "h2", "h3", "h4", "h5", "h6":
			return "\n\n" + anchor + "\n" + strings.Repeat("#", int(n.Data[1]-'0')) + " " + strings.TrimSpace(t) + "\n\n"
		case "p", "div", "section", "article", "header", "footer", "figure", "figcaption", "main":
			if strings.TrimSpace(t) == "" {
				return ""
			}
			return "\n\n" + anchor + t + "\n\n"
		case "a":
			u, e := url.Parse(attrs["href"])
			if e != nil || attrs["href"] == "" {
				return t
			}
			u = base.ResolveReference(u)
			if u.Scheme != "https" && u.Scheme != "http" {
				return t
			}
			label := strings.TrimSpace(whitespace.ReplaceAllString(t, " "))
			if label == "" {
				return ""
			}
			return "[" + label + "](" + strings.NewReplacer("(", "%28", ")", "%29", " ", "%20").Replace(u.String()) + ")"
		case "strong", "b":
			return "**" + strings.TrimSpace(t) + "**"
		case "em", "i", "cite":
			return "*" + strings.TrimSpace(t) + "*"
		case "br":
			return "\n"
		case "ul", "ol":
			var lines []string
			index := 0
			for c := n.FirstChild; c != nil; c = c.NextSibling {
				if c.Type != html.ElementNode || c.Data != "li" {
					continue
				}
				index++
				prefix := "- "
				if n.Data == "ol" {
					prefix = fmt.Sprintf("%d. ", index)
				}
				lines = append(lines, prefix+strings.ReplaceAll(strings.TrimSpace(children(c)), "\n", "\n  "))
			}
			return "\n\n" + strings.Join(lines, "\n") + "\n\n"
		case "blockquote":
			return "\n\n> " + strings.ReplaceAll(strings.TrimSpace(t), "\n", "\n> ") + "\n\n"
		case "tr":
			return "\n" + strings.TrimSpace(t) + "\n"
		case "td", "th":
			return " | " + strings.TrimSpace(t) + " | "
		case "img":
			return "[Image omitted; see official page]"
		}
		return anchor + t
	}
	text := strings.TrimSpace(blankLines.ReplaceAllString(render(articles[0]), "\n\n")) + "\n"
	if len(strings.TrimSpace(articlesText(articles[0]))) < 100 {
		return nil, errors.New("article is empty or incomplete")
	}
	if len(text) > maxReadable {
		return nil, errors.New("readable article exceeds 128 KiB; previous version retained")
	}
	return []byte(text), nil
}
func articlesText(n *html.Node) string {
	if n.Type == html.TextNode {
		return n.Data
	}
	if n.Data == "script" || n.Data == "style" {
		return ""
	}
	var b strings.Builder
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		b.WriteString(articlesText(c))
	}
	return b.String()
}
