package robots

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestCompiledPolicySemanticsAndRuleCap(t *testing.T) {
	txt := `
User-agent: *
Disallow: /private/
Allow: /private/public.html$
Disallow: /search/*.pdf$
Crawl-delay: 2.5

User-agent: TIDED
Disallow: /secret/
Allow: /secret/open
Crawl-delay: 1
`
	c := Compile(txt)
	if c.Delay() != time.Second {
		t.Fatalf("delay = %v, want 1s", c.Delay())
	}
	if ok, _ := c.Match("/secret/foo", ""); ok {
		t.Fatalf("expected /secret/foo disallowed")
	}
	if ok, _ := c.Match("/secret/open/page", ""); !ok {
		t.Fatalf("expected /secret/open/page allowed")
	}
	if ok, _ := c.Match("/private/foo", ""); !ok {
		t.Fatalf("expected more-specific TIDED group to override * group")
	}

	// Wildcard + exact end-anchor in * group.
	cWild := Compile("User-agent: *\nDisallow: /docs/*.pdf$\nAllow: /docs/public.pdf$\n")
	if ok, _ := cWild.Match("/docs/secret.pdf", ""); ok {
		t.Fatalf("expected /docs/secret.pdf disallowed")
	}
	if ok, _ := cWild.Match("/docs/secret.pdf.html", ""); !ok {
		t.Fatalf("expected /docs/secret.pdf.html allowed because of $ anchor")
	}
	if ok, _ := cWild.Match("/docs/public.pdf", ""); !ok {
		t.Fatalf("expected /docs/public.pdf allowed by longer Allow rule")
	}

	// Adversarial large robots.txt is bounded at MaxRules.
	var sb strings.Builder
	sb.WriteString("User-agent: *\n")
	for i := 0; i < MaxRules+500; i++ {
		fmt.Fprintf(&sb, "Disallow: /p%d/*\n", i)
	}
	big := Compile(sb.String())
	if len(big.rules) != MaxRules {
		t.Fatalf("compiled %d rules, want cap %d", len(big.rules), MaxRules)
	}
}
