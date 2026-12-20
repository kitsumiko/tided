package search

import "testing"

func TestValidateSeedURLBlocksAlternateIPAndCGNAT(t *testing.T) {
	blocked := []string{
		"http://2130706433/secret",
		"http://0x7f000001/secret",
		"http://0177.0.0.1/secret",
		"http://127.1/secret",
		"http://0.1.2.3/secret",
		"http://100.100.100.200/latest/meta-data/",
		"http://169.254.169.254/latest/meta-data/",
		"http://0xa9fea9fe/latest/meta-data/",
		"http://metadata.google.internal/computeMetadata/v1/",
	}
	for _, raw := range blocked {
		if _, ok := validateSeedURL(raw, false); ok {
			t.Errorf("validateSeedURL(%q, allowLocal=false) = true, want false", raw)
		}
	}
	// Even with allowLocal=true, IMDS, CGNAT, and 0.0.0.0/8 must remain blocked.
	alwaysBlocked := []string{
		"http://0.1.2.3/secret",
		"http://100.100.100.200/latest/meta-data/",
		"http://169.254.169.254/latest/meta-data/",
		"http://0xa9fea9fe/latest/meta-data/",
		"http://metadata.google.internal/computeMetadata/v1/",
	}
	for _, raw := range alwaysBlocked {
		if _, ok := validateSeedURL(raw, true); ok {
			t.Errorf("validateSeedURL(%q, allowLocal=true) = true, want false", raw)
		}
	}
}
