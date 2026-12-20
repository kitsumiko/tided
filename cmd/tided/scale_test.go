package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync/atomic"
	"testing"
	"time"

	"github.com/tided-io/tided/internal/fetch"
	"github.com/tided-io/tided/internal/store"
)

func TestConcurrentWarmPoolIsolationShardingAnd304(t *testing.T) {
	if os.Getenv("TIDED_CI_SKIP_LOOPBACK") == "1" {
		t.Skip("requires loopback HTTP")
	}
	t.Setenv("TIDED_HOME", t.TempDir())
	t.Setenv("TIDED_ALLOW_LOOPBACK", "1")

	const origins = 5
	const perOrigin = 10
	servers := make([]*httptest.Server, origins)
	robotsHits := make([]atomic.Int32, origins)
	notModHits := atomic.Int32{}

	for o := 0; o < origins; o++ {
		idx := o
		servers[o] = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/robots.txt" {
				robotsHits[idx].Add(1)
				w.Header().Set("Content-Type", "text/plain")
				_, _ = w.Write([]byte("User-agent: *\nAllow: /\n"))
				return
			}
			etag := fmt.Sprintf(`"o%d-%s"`, idx, r.URL.Path)
			if r.Header.Get("If-None-Match") == etag {
				notModHits.Add(1)
				w.WriteHeader(http.StatusNotModified)
				return
			}
			// Simulate one slow origin (origin 0) to prove concurrent healthy origins aren't blocked.
			if idx == 0 {
				time.Sleep(15 * time.Millisecond)
			}
			w.Header().Set("Content-Type", "text/plain")
			w.Header().Set("ETag", etag)
			_, _ = fmt.Fprintf(w, "origin=%d path=%s\n", idx, r.URL.Path)
		}))
		defer servers[o].Close()
	}

	bin := filepath.Join(t.TempDir(), "tided-scale-bin")
	if runtime.GOOS == "windows" {
		bin += ".exe"
	}
	if out, err := exec.Command("go", "build", "-o", bin, ".").CombinedOutput(); err != nil {
		t.Fatalf("build test binary: %v\n%s", err, out)
	}

	mods := make([]store.Module, 0, origins*perOrigin)
	for o := 0; o < origins; o++ {
		for p := 0; p < perOrigin; p++ {
			mods = append(mods, store.Module{
				Project:       "scale",
				Name:          fmt.Sprintf("o%d-p%02d", o, p),
				Source:        fmt.Sprintf("%s/page/%d", servers[o].URL, p),
				Schedule:      "1h",
				Shape:         "raw",
				HostInterval:  "1ms",
				MaxConcurrent: 4,
			})
		}
	}
	if err := store.AddBatch(mods); err != nil {
		t.Fatalf("AddBatch: %v", err)
	}

	pool := fetch.NewWorkerPool(bin, 4, 8)
	defer pool.Close()

	// Shard 1/2 + Shard 2/2 must fetch 100% of modules with zero missed modules.
	sh1, _ := store.ParseShard("1/2")
	sh2, _ := store.ParseShard("2/2")
	if err := fetchDueWithOptions(FetchOptions{Project: "scale", Concurrency: 16, Shard: sh1, Pool: pool, Quiet: true}); err != nil {
		t.Fatalf("shard 1/2 cold sweep: %v", err)
	}
	if err := fetchDueWithOptions(FetchOptions{Project: "scale", Concurrency: 16, Shard: sh2, Pool: pool, Quiet: true}); err != nil {
		t.Fatalf("shard 2/2 cold sweep: %v", err)
	}

	for _, m := range mods {
		st := store.GetState(m.Project, m.Name)
		if st.Versions != 1 || st.ETag == "" || len(st.ContentRootSHA256) != 64 {
			t.Fatalf("module %s state invalid after cold sharded sweep: %+v", m.Name, st)
		}
	}

	// Each origin must have fetched /robots.txt EXACTLY ONCE across all 10 modules on that origin!
	for o := 0; o < origins; o++ {
		if h := robotsHits[o].Load(); h != 1 {
			t.Fatalf("origin %d fetched /robots.txt %d times across %d modules; want exactly 1", o, h, perOrigin)
		}
	}

	// Second forced sweep through the same warm pool must achieve 50/50 HTTP 304 Not Modified.
	if err := fetchDueWithOptions(FetchOptions{Project: "scale", Force: true, Concurrency: 16, Pool: pool, Quiet: true}); err != nil {
		t.Fatalf("warm 304 sweep: %v", err)
	}
	if got := notModHits.Load(); got != origins*perOrigin {
		t.Fatalf("304 Not Modified count = %d, want %d", got, origins*perOrigin)
	}
	// /robots.txt must STILL be 1 per origin thanks to the warm 15m TTL cache!
	for o := 0; o < origins; o++ {
		if h := robotsHits[o].Load(); h != 1 {
			t.Fatalf("origin %d re-fetched /robots.txt (%d hits) despite warm 15m cache", o, h)
		}
	}
}
