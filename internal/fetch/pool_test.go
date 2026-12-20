package fetch

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/tided-io/tided/internal/netguard"
)

func TestServeWorkerPoolReusesRobotsAndHandlesConcurrentRequests(t *testing.T) {
	t.Setenv(netguard.EnvAllowLoopback, "1")

	var robotsHits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/robots.txt" {
			robotsHits.Add(1)
			w.Header().Set("Content-Type", "text/plain")
			_, _ = w.Write([]byte("User-agent: *\nAllow: /\n"))
			return
		}
		if r.Header.Get("If-None-Match") == `"v1"` {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		w.Header().Set("Content-Type", "text/plain")
		w.Header().Set("ETag", `"v1"`)
		_, _ = fmt.Fprintf(w, "body for %s\n", r.URL.Path)
	}))
	defer srv.Close()

	var stdin bytes.Buffer
	const total = 12
	for i := 1; i <= total; i++ {
		pr := PoolRequest{
			ID: uint64(i),
			Req: WorkerRequest{
				Source:         fmt.Sprintf("%s/page-%d", srv.URL, i),
				Shape:          "raw",
				HostIntervalMS: 1,
				MaxConcurrent:  4,
			},
		}
		b, _ := json.Marshal(pr)
		stdin.Write(b)
		stdin.WriteByte('\n')
	}
	// Also send one conditional 304 request.
	condReq, _ := json.Marshal(PoolRequest{
		ID: total + 1,
		Req: WorkerRequest{
			Source:         srv.URL + "/page-1",
			Shape:          "raw",
			HostIntervalMS: 1,
			ETag:           `"v1"`,
		},
	})
	stdin.Write(condReq)
	stdin.WriteByte('\n')

	var stdout bytes.Buffer
	if err := ServeWorkerPool(context.Background(), &stdin, &stdout, 8); err != nil {
		t.Fatalf("ServeWorkerPool: %v", err)
	}

	got := map[uint64]WorkerResponse{}
	for _, line := range strings.Split(strings.TrimSpace(stdout.String()), "\n") {
		var pr PoolResponse
		if err := json.Unmarshal([]byte(line), &pr); err != nil {
			t.Fatalf("unmarshal pool response %q: %v", line, err)
		}
		got[pr.ID] = pr.Resp
	}
	if len(got) != total+1 {
		t.Fatalf("got %d responses, want %d", len(got), total+1)
	}
	for i := uint64(1); i <= total; i++ {
		if got[i].Error != "" || len(got[i].Files) != 1 {
			t.Fatalf("req %d failed: %+v", i, got[i])
		}
	}
	if !got[total+1].NotModified {
		t.Fatalf("expected 304 NotModified on conditional request, got %+v", got[total+1])
	}
	// Because all 13 requests hit the same origin inside one warm pooled worker with per-origin
	// robots singleflight, /robots.txt must be fetched EXACTLY ONCE.
	if hits := robotsHits.Load(); hits != 1 {
		t.Fatalf("warm worker fetched /robots.txt %d times for 13 same-origin requests; want exactly 1", hits)
	}
}
