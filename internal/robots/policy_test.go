package robots

import "testing"

func TestEmptyPathIsRoot(t *testing.T) {
	if allow, _ := Policy("User-agent: *\nDisallow: /\n", "", ""); allow {
		t.Fatal("origin without a trailing slash bypassed root disallow")
	}
}
