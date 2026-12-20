//go:build ignore

package main

import (
	"flag"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"syscall"
	"time"
)

func main() {
	urls := flag.Int("urls", 1000, "total URL modules to benchmark")
	origins := flag.Int("origins", 20, "distinct local HTTP origins")
	conc := flag.Int("concurrency", 64, "tided -concurrency setting")
	shape := flag.String("shape", "page", "module shape (page or raw)")
	binPath := flag.String("bin", "", "path to compiled tided binary")
	flag.Parse()

	if *binPath == "" {
		fmt.Fprintln(os.Stderr, "scale_harness requires -bin <path-to-tided>")
		os.Exit(2)
	}
	if *origins < 1 {
		*origins = 1
	}
	if *urls < *origins {
		*origins = *urls
	}

	work, err := os.MkdirTemp("", "tided-scale-bench-*")
	if err != nil {
		panic(err)
	}
	defer os.RemoveAll(work)

	servers := make([]*httptest.Server, *origins)
	var robotsHits atomic.Int64
	var ok200Hits atomic.Int64
	var ok304Hits atomic.Int64

	for o := 0; o < *origins; o++ {
		oIdx := o
		servers[o] = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/robots.txt" {
				robotsHits.Add(1)
				w.Header().Set("Content-Type", "text/plain")
				_, _ = w.Write([]byte("User-agent: *\nAllow: /\n"))
				return
			}
			etag := fmt.Sprintf(`"e-%d-%s"`, oIdx, r.URL.Path)
			if r.Header.Get("If-None-Match") == etag {
				ok304Hits.Add(1)
				w.WriteHeader(http.StatusNotModified)
				return
			}
			ok200Hits.Add(1)
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Header().Set("ETag", etag)
			// 50% of modules share an identical canonical body across origin pairs to verify blob dedupe.
			bodyID := r.URL.Path
			if strings.HasSuffix(r.URL.Path, "0") || strings.HasSuffix(r.URL.Path, "2") || strings.HasSuffix(r.URL.Path, "4") || strings.HasSuffix(r.URL.Path, "6") || strings.HasSuffix(r.URL.Path, "8") {
				bodyID = "shared-even-doc"
			}
			_, _ = fmt.Fprintf(w, "<!doctype html><html><head><title>Doc %s</title></head><body><main><h1>Document %s</h1><p>Origin %d payload for scale benchmark verification with realistic HTML structure and boilerplate removal.</p></main></body></html>\n", bodyID, bodyID, oIdx)
		}))
		defer servers[o].Close()
	}

	projDir := filepath.Join(work, "proj")
	homeDir := filepath.Join(work, "home")
	if err := os.MkdirAll(projDir, 0o755); err != nil {
		panic(err)
	}

	var manifest strings.Builder
	manifest.WriteString("[project]\nname = \"scalebench\"\n\n")
	for i := 0; i < *urls; i++ {
		srv := servers[i%*origins]
		fmt.Fprintf(&manifest, "[[module]]\nname = \"m-%05d\"\nsource = \"%s/item/%05d\"\nschedule = \"1h\"\nshape = %q\nhost_interval = \"1ms\"\nmax_concurrent = 8\n\n",
			i, srv.URL, i, *shape)
	}
	if err := os.WriteFile(filepath.Join(projDir, "tided.toml"), []byte(manifest.String()), 0o644); err != nil {
		panic(err)
	}

	env := append(os.Environ(),
		"TIDED_HOME="+homeDir,
		"TIDED_ALLOW_LOOPBACK=1",
	)

	runStep := func(label string, args ...string) (time.Duration, int64) {
		start := time.Now()
		cmd := exec.Command(*binPath, args...)
		cmd.Dir = projDir
		cmd.Env = env
		out, err := cmd.CombinedOutput()
		dur := time.Since(start)
		if err != nil {
			fmt.Fprintf(os.Stderr, "%s FAILED (%v):\n%s\n", label, err, string(out))
			os.Exit(1)
		}
		var maxRSSBytes int64
		if ru, ok := cmd.ProcessState.SysUsage().(*syscall.Rusage); ok && ru != nil {
			// macOS reports Maxrss in bytes; Linux reports KiB.
			maxRSSBytes = ru.Maxrss
		}
		return dur, maxRSSBytes
	}

	coldDur, coldRSS := runStep("cold-sync", "sync", "-once", "-concurrency", fmt.Sprintf("%d", *conc), "-quiet")
	coldRobots := robotsHits.Load()
	cold200 := ok200Hits.Load()

	// Warm 304 pass via `tided fetch -force` (reuses catalog.json + sends If-None-Match).
	warmDur, warmRSS := runStep("warm-304", "fetch", "-project", "scalebench", "-force", "-concurrency", fmt.Sprintf("%d", *conc), "-quiet")
	warm304 := ok304Hits.Load()
	totalRobots := robotsHits.Load()

	blobCount := 0
	var blobBytes int64
	_ = filepath.WalkDir(filepath.Join(homeDir, "blobs"), func(p string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			blobCount++
			if info, ierr := d.Info(); ierr == nil {
				blobBytes += info.Size()
			}
		}
		return nil
	})

	fmt.Printf("BENCH urls=%d origins=%d concurrency=%d shape=%s\n", *urls, *origins, *conc, *shape)
	fmt.Printf("  cold_sync:  %6.2fs  (%7.1f urls/s)  200s=%d  robots_fetches=%d (1 per origin target=%d)  parent_maxrss=%d\n",
		coldDur.Seconds(), float64(*urls)/coldDur.Seconds(), cold200, coldRobots, *origins, coldRSS)
	fmt.Printf("  warm_304:   %6.2fs  (%7.1f urls/s)  304s=%d  total_robots=%d  parent_maxrss=%d\n",
		warmDur.Seconds(), float64(*urls)/warmDur.Seconds(), warm304, totalRobots, warmRSS)
	fmt.Printf("  blob_pool:  %d unique sharded blobs (%d KiB total for %d modules)\n",
		blobCount, blobBytes/1024, *urls)

	if cold200 != int64(*urls) || warm304 != int64(*urls) {
		fmt.Fprintf(os.Stderr, "FAIL: expected %d 200s and %d 304s (got %d / %d)\n", *urls, *urls, cold200, warm304)
		os.Exit(1)
	}
}
