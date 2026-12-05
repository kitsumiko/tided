package news

import (
	"encoding/xml"
	"fmt"
	"net/url"
	"strings"
	"unicode/utf8"

	"golang.org/x/net/html"
)

type candidate struct{ ID, URL, Title, Published, Updated, Author, IdentityMethod string }
type feedLink struct {
	Href string `xml:"href,attr"`
	Rel  string `xml:"rel,attr"`
}

func parseFeed(body []byte, base string) ([]candidate, error) {
	// Separate RSS and Atom entry structs avoid treating a text link as an attribute link.
	type rssItem struct {
		GUID    string `xml:"guid"`
		Title   string `xml:"title"`
		Link    string `xml:"link"`
		PubDate string `xml:"pubDate"`
		Date    string `xml:"date"`
		Author  string `xml:"creator"`
	}
	var f struct {
		XMLName xml.Name
		Entries []struct {
			ID        string     `xml:"id"`
			Title     string     `xml:"title"`
			Links     []feedLink `xml:"link"`
			Published string     `xml:"published"`
			Updated   string     `xml:"updated"`
			Author    string     `xml:"author>name"`
		} `xml:"entry"`
		Channel struct {
			Items []rssItem `xml:"item"`
		} `xml:"channel"`
		Items []rssItem `xml:"item"`
	}
	if err := xml.Unmarshal(body, &f); err != nil {
		return nil, fmt.Errorf("news feed XML: %w", err)
	}
	var out []candidate
	switch f.XMLName.Local {
	case "feed":
		for _, e := range f.Entries {
			link := ""
			for _, l := range e.Links {
				if l.Rel == "" || l.Rel == "alternate" {
					link = l.Href
					break
				}
			}
			out = append(out, candidate{ID: e.ID, URL: link, Title: e.Title, Published: e.Published, Updated: e.Updated, Author: e.Author})
		}
	case "rss", "RDF":
		items := f.Channel.Items
		if f.XMLName.Local == "RDF" {
			items = f.Items
		}
		for _, e := range items {
			date := e.PubDate
			if date == "" {
				date = e.Date
			}
			out = append(out, candidate{ID: e.GUID, URL: e.Link, Title: e.Title, Published: date, Author: e.Author})
		}
	default:
		return nil, fmt.Errorf("news source is neither RSS nor Atom")
	}
	b, _ := webURL(base)
	for i := range out {
		e := &out[i]
		e.ID = strings.TrimSpace(e.ID)
		e.Title = strings.TrimSpace(e.Title)
		link, err := url.Parse(strings.TrimSpace(e.URL))
		if err != nil || e.URL == "" {
			e.URL = ""
			continue
		}
		e.URL = b.ResolveReference(link).String()
		if u, err := webURL(e.URL); err == nil {
			e.URL = u.String()
		}
		e.IdentityMethod = "publisher_id"
		if e.ID == "" {
			e.ID = e.URL
			e.IdentityMethod = "url"
		}
	}
	return out, nil
}

type article struct{ Title, Published, Updated, Author, Canonical, Text string }

func attr(n *html.Node, key string) string {
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val
		}
	}
	return ""
}
func clean(s string) string { return strings.Join(strings.Fields(s), " ") }
func plain(n *html.Node) string {
	if n.Type == html.ElementNode {
		switch n.Data {
		case "script", "style", "noscript", "nav", "footer", "aside", "svg", "form", "button", "iframe", "template":
			return ""
		}
	}
	if n.Type == html.TextNode {
		return n.Data
	}
	var b strings.Builder
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		b.WriteString(plain(c))
	}
	switch n.Data {
	case "p", "div", "section", "article", "main", "li", "br", "h1", "h2", "h3", "h4", "h5", "h6", "tr", "blockquote", "pre":
		b.WriteByte('\n')
	case "td", "th":
		b.WriteByte(' ')
	}
	return b.String()
}
func parseArticle(body []byte, base, selector string) (article, error) {
	var a article
	if !utf8.Valid(body) {
		return a, fmt.Errorf("news article must be UTF-8")
	}
	doc, err := html.Parse(strings.NewReader(string(body)))
	if err != nil {
		return a, err
	}
	var articles, mains, selected []*html.Node
	var walk func(*html.Node, bool)
	walk = func(n *html.Node, inArticle bool) {
		if n.Type == html.ElementNode {
			switch n.Data {
			case "title":
				a.Title = clean(plain(n))
			case "meta":
				key := strings.ToLower(attr(n, "property"))
				if key == "" {
					key = strings.ToLower(attr(n, "name"))
				}
				switch key {
				case "article:published_time":
					a.Published = attr(n, "content")
				case "article:modified_time":
					a.Updated = attr(n, "content")
				case "author":
					a.Author = attr(n, "content")
				}
			case "link":
				if strings.EqualFold(attr(n, "rel"), "canonical") {
					if u, e := url.Parse(attr(n, "href")); e == nil {
						b, _ := webURL(base)
						u = b.ResolveReference(u)
						if u.User == nil && (u.Scheme == "http" || u.Scheme == "https") {
							a.Canonical = u.String()
						}
					}
				}
			}
			if selector != "" && ((strings.HasPrefix(selector, "#") && attr(n, "id") == selector[1:]) || n.Data == selector) {
				selected = append(selected, n)
			}
			if n.Data == "article" && !inArticle {
				articles = append(articles, n)
				inArticle = true
			}
			if n.Data == "main" {
				mains = append(mains, n)
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c, inArticle)
		}
	}
	walk(doc, false)
	if selector == "" {
		selected = articles
		if len(articles) == 0 {
			selected = mains
		}
	}
	if len(selected) != 1 {
		return a, fmt.Errorf("news extraction needs one article/main or explicit selector; found %d", len(selected))
	}
	var title func(*html.Node)
	title = func(n *html.Node) {
		if n.Type == html.ElementNode && n.Data == "h1" {
			a.Title = clean(plain(n))
			return
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			title(c)
		}
	}
	title(selected[0])
	var lines []string
	for _, l := range strings.Split(plain(selected[0]), "\n") {
		if l = clean(l); l != "" {
			lines = append(lines, l)
		}
	}
	a.Text = strings.Join(lines, "\n") + "\n"
	if len(strings.TrimSpace(a.Text)) < 80 {
		return a, fmt.Errorf("news article empty or incomplete (under 80 bytes)")
	}
	if len(a.Text) > MaxTextBytes {
		return a, fmt.Errorf("news article exceeds readable limit")
	}
	return a, nil
}
