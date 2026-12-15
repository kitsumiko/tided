package robots

import "testing"

func TestEmptyPathIsRoot(t *testing.T) {
	if allow, _ := Policy("User-agent: *\nDisallow: /\n", "", ""); allow {
		t.Fatal("origin without a trailing slash bypassed root disallow")
	}
}

func TestSitemapsExtraction(t *testing.T) {
	raw := `
# comment
User-agent: *
Disallow: /private/
Sitemap: https://EXAMPLE.ORG/sitemap_index.xml # inline comment
sitemap: https://example.org/sitemap_b.xml
Sitemap: https://example.org/sitemap_index.xml
Sitemap: javascript:alert(1)
Sitemap: https://user:pass@example.org/bad.xml
Sitemap: /relative/ignored.xml
`
	got := Sitemaps(raw)
	if len(got) != 2 || got[0] != "https://example.org/sitemap_b.xml" || got[1] != "https://example.org/sitemap_index.xml" {
		t.Fatalf("unexpected sitemaps: %v", got)
	}
}
