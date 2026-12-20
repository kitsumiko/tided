package discover

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/tided-io/tided/internal/fetch"
	"github.com/tided-io/tided/internal/netguard"
)

func TestDiscoverSameOriginBlocksRedirectToOffHostAndIMDS(t *testing.T) {
	offHostHits := 0
	offHost := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		offHostHits++
		_, _ = w.Write([]byte("secret off-host"))
	}))
	defer offHost.Close()

	seed := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/robots.txt":
			_, _ = w.Write([]byte("User-agent: *\nAllow: /\n"))
		case "/bounce-offhost":
			http.Redirect(w, r, offHost.URL+"/secret", http.StatusFound)
		case "/bounce-imds":
			http.Redirect(w, r, "http://169.254.169.254/latest/meta-data/", http.StatusFound)
		default:
			http.NotFound(w, r)
		}
	}))
	defer seed.Close()

	// Same-origin enabled (default): redirect to off-host server MUST be blocked without touching offHost.
	c := fetch.NewClientWithPolicy(netguard.Policy{AllowLoopback: true})
	c.MinInterval = 0
	rep, err := ExecuteWithClient(context.Background(), c, Request{
		Mode:     ModeProbe,
		SeedURLs: []string{seed.URL + "/bounce-offhost"},
	})
	if err != nil {
		t.Fatalf("ExecuteWithClient returned fatal error: %v", err)
	}
	if offHostHits != 0 {
		t.Fatalf("off-host server was hit %d times despite same_origin=true", offHostHits)
	}
	if !strings.Contains(rep.Error, "redirect outside allowed origin") {
		t.Fatalf("expected off-host redirect error, got %q (limits=%v)", rep.Error, rep.LimitsHit)
	}

	// Redirect to IMDS MUST also be blocked.
	rep2, err := ExecuteWithClient(context.Background(), c, Request{
		Mode:     ModeProbe,
		SeedURLs: []string{seed.URL + "/bounce-imds"},
	})
	if err != nil {
		t.Fatalf("ExecuteWithClient IMDS returned fatal error: %v", err)
	}
	if !strings.Contains(rep2.Error, "blocked") {
		t.Fatalf("expected IMDS redirect blocked error, got %q", rep2.Error)
	}
}
