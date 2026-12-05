package budget

import (
	"testing"
	"time"
)

func TestParseSize(t *testing.T) {
	for in, want := range map[string]int{"8MB": 8 << 20, "256KB": 256 << 10, "1024": 1024, "2 kb": 2048, "1GB": 1 << 30} {
		got, err := ParseSize(in)
		if err != nil || got != want {
			t.Errorf("ParseSize(%q) = %d, %v; want %d", in, got, err, want)
		}
	}
	if _, err := ParseSize("lots"); err == nil {
		t.Error("ParseSize(lots) should fail")
	}
}

func TestDayCounterResetsAtMidnight(t *testing.T) {
	t.Setenv("TIDED_HOME", t.TempDir())
	d1 := time.Date(2026, 11, 10, 23, 59, 0, 0, time.UTC)
	d2 := d1.Add(2 * time.Minute) // 2026-11-11 00:01 UTC
	if err := Charge("h", d1, 500); err != nil {
		t.Fatal(err)
	}
	if got := Used("h", d1); got != 500 {
		t.Fatalf("Used on day 1 = %d, want 500", got)
	}
	if got := Used("h", d2); got != 0 {
		t.Fatalf("Used after midnight = %d, want 0", got)
	}
	if got := Used("other", d1); got != 0 {
		t.Fatalf("another harness shares the counter: %d", got)
	}
}

func TestDecide(t *testing.T) {
	t.Setenv("TIDED_HOME", t.TempDir())
	est := func(n int) int { return (n + 3) / 4 }
	c := Ceilings{BytesPerRead: 1000, TokensPerRead: 50, TokensPerDay: 100}
	now := time.Now()
	d := Decide(c, "h", now, 0, est)
	if d.Refused != "" || est(d.MaxBytes) > 50 {
		t.Fatalf("per-read ceiling not applied: %+v", d)
	}
	if d := Decide(c, "h", now, 100, est); d.MaxBytes != 100 {
		t.Fatalf("requested smaller slice not honoured: %+v", d)
	}
	_ = Charge("h", now, 100)
	if d := Decide(c, "h", now, 0, est); d.Refused != "tokens_per_day" {
		t.Fatalf("day ceiling not applied: %+v", d)
	}
}
