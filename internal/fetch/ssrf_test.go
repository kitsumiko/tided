package fetch

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/tided-io/tided/internal/netguard"
)

func TestSSRFBlockedByDefaultAndOnRedirects(t *testing.T) {
	// Ensure default policy (TIDED_ALLOW_LOOPBACK unset) blocks direct loopback requests.
	t.Setenv(netguard.EnvAllowLoopback, "")

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/robots.txt":
			_, _ = w.Write([]byte("User-agent: *\nAllow: /\n"))
		case "/to-imds":
			http.Redirect(w, r, "http://169.254.169.254/latest/meta-data/", http.StatusFound)
		case "/to-private":
			http.Redirect(w, r, "http://10.0.0.1/admin", http.StatusFound)
		case "/to-alt-ip":
			http.Redirect(w, r, "http://0xa9fea9fe/latest/meta-data/", http.StatusFound)
		case "/to-other-origin":
			http.Redirect(w, r, "https://example.com/landing", http.StatusFound)
		default:
			_, _ = w.Write([]byte("hello"))
		}
	}))
	defer srv.Close()

	// 1. Default strict client MUST block loopback directly.
	strict := NewClient()
	strict.MinInterval = 0
	if _, err := strict.FetchConditional(context.Background(), srv.URL+"/page", MaxBytes, "", ""); err == nil {
		t.Fatalf("default NewClient() should block loopback URL %s", srv.URL)
	}

	// 2. Even with AllowLoopback=true (local dev/tests), redirects to IMDS, RFC1918, and hex IMDS MUST fail closed.
	lb := NewClientWithPolicy(netguard.Policy{AllowLoopback: true})
	lb.MinInterval = 0
	for _, path := range []string{"/to-imds", "/to-private", "/to-alt-ip"} {
		_, err := lb.FetchConditional(context.Background(), srv.URL+path, MaxBytes, "", "")
		if err == nil || !strings.Contains(err.Error(), "blocked") {
			t.Fatalf("redirect %s: got err=%v, want netguard blocked error", path, err)
		}
	}

	// 3. RedirectFilter blocks cross-origin redirect even before dialing destination.
	lb.RedirectFilter = func(next *url.URL) error {
		return &url.Error{Op: "redirect", URL: next.String(), Err: http.ErrUseLastResponse}
	}
	if _, err := lb.FetchConditional(context.Background(), srv.URL+"/to-other-origin", MaxBytes, "", ""); err == nil {
		t.Fatalf("expected RedirectFilter to block /to-other-origin")
	}
}
