#!/bin/sh
# M2.8 acceptance gate (docs/design/discovery.md, R-47..R-50):
# Proves against offline loopback HTTP fixtures:
#   1. Surface discovery on a thin JS shell with <link rel="alternate"> RSS + robots.txt Sitemap:
#      diagnoses thin_spa_shell, surfaces static JS api_hints, discovers RSS + sitemap,
#      emits a valid parseable tided.toml (-emit-toml), and exports graphula/v1 features (-features).
#   2. 404 relocation recovery (/download/download.shtml -> /download.html) without mutating files,
#      and unobserved HTML features export strictly as JSON null.
#   3. Goal-directed bounded dig (-mode dig -max-depth 2 -max-pages 3 -match "release|title-26")
#      descends pagination + <main> table matches, skips robots-disallowed /private/ and unlisted
#      external hosts, records linked .zip artifacts without downloading them, surfaces static JS
#      api_hints, and reports tripped ceilings in limits_hit[].
#   4. Fail-closed missing external discovery driver and isolated custom external discovery driver
#      verifying stripped environment ($TIDED_HOME/$HOME absent).
#   5. BYOK ephemeral seed search (R-51): loopback Brave, Google CSE, SearXNG (200 + 403), and
#      isolated external `tided-search-<slug>` adapter verifying snippet non-retention, SSRF/IMDS
#      filtering, credential non-leak into discover-worker, and -query -> -emit-toml -> sync -once.
#   6. Atomic `-mode probe` (strictly 1 robots + 1 target GET, zero sitemap/feed fetches) and
#      stateless `tided gate -input -` piping against `examples/policy-gate/discovery-escalation.graphula.json`.
# exit 0 = met.
set -eu
cd "$(dirname "$0")/../.."

work=$(mktemp -d)
export TIDED_HOME="$work/home"
export TIDED_ALLOW_LOOPBACK=1
srv_pid=""
cleanup() {
  if [ -n "$srv_pid" ]; then
    kill "$srv_pid" 2>/dev/null || true
    wait "$srv_pid" 2>/dev/null || true
  fi
  rm -rf "$work"
}
trap cleanup EXIT INT TERM

CGO_ENABLED=0 go build -o "$work/tided" ./cmd/tided
T="$work/tided"

port_file="$work/port"
hits_file="$work/hits.log"

python3 - "$port_file" "$hits_file" <<'PY' >/dev/null 2>&1 &
import http.server, socketserver, sys

port_file, hits_file = sys.argv[1], sys.argv[2]

class ReusableServer(socketserver.TCPServer):
    allow_reuse_address = True

class Handler(http.server.BaseHTTPRequestHandler):
    def log_message(self, fmt, *args):
        pass
    def do_GET(self):
        with open(hits_file, "a", encoding="utf-8") as hf:
            hf.write(self.path + "\n")
        host = f"127.0.0.1:{self.server.server_address[1]}"
        p = self.path
        if p == "/robots.txt":
            body = f"User-agent: *\nDisallow: /private/\nSitemap: http://{host}/sitemap_index.xml\n"
            self._send(200, "text/plain", body)
        elif p == "/sitemap_index.xml":
            body = f"<sitemapindex><sitemap><loc>http://{host}/sitemap-main.xml</loc></sitemap></sitemapindex>"
            self._send(200, "application/xml", body)
        elif p == "/sitemap-main.xml":
            body = (
                f"<urlset>"
                f"<url><loc>http://{host}/rss/uscode.xml</loc></url>"
                f"<url><loc>http://{host}/download.html</loc></url>"
                f"<url><loc>http://{host}/about.html</loc></url>"
                f"</urlset>"
            )
            self._send(200, "application/xml", body)
        elif p == "/app/collection/USCODE":
            body = (
                '<!doctype html><html><head><title>Collection SPA</title>'
                '<link rel="alternate" type="application/rss+xml" title="USCODE Feed" href="/rss/uscode.xml">'
                '</head><body><div id="root"></div>'
                '<script>fetch("/api/v1/collections/USCODE.json");</script></body></html>'
            )
            self._send(200, "text/html", body)
        elif p == "/rss/uscode.xml":
            body = '<?xml version="1.0"?><rss version="2.0"><channel><title>USCODE</title><item><title>Title 26</title></item></channel></rss>'
            self._send(200, "application/rss+xml", body, {"Last-Modified": "Sun, 14 Dec 2026 00:00:00 GMT"})
        elif p == "/download/download.shtml":
            self._send(404, "text/html", "<html><body>404 Not Found</body></html>")
        elif p == "/download/" or p == "/":
            self._send(200, "text/html", '<html><body><a href="/download.html">Download Title 26</a><a href="/about.html">About</a></body></html>')
        elif p == "/download.html":
            self._send(200, "text/html", '<html><body><h1>Downloads</h1><a href="/files/xml_usc26.zip">Title 26 ZIP</a></body></html>')
        elif p == "/about.html":
            self._send(200, "text/html", '<html><body><h1>About</h1></body></html>')
        elif p == "/dig/index.html":
            body = (
                '<!doctype html><html><head><title>Archive Index</title></head><body>'
                '<nav><a href="/dig/noise-1.html">Noise 1</a><a href="/dig/noise-2.html">Noise 2</a></nav>'
                '<main><table><tr><td><a href="/dig/releases/title-26.html">Title 26 Releases</a></td></tr></table>'
                '<a rel="next" href="/dig/page2.html">Next</a>'
                '<a href="/private/secret-release.html">Secret Release</a>'
                '<a href="https://offhost.invalid/release.html">Offhost</a>'
                '</main></body></html>'
            )
            self._send(200, "text/html", body)
        elif p == "/dig/page2.html":
            body = (
                '<!doctype html><html><head><title>Archive Page 2</title></head><body>'
                '<main><a href="/dig/releases/2026-release.html">2026 Release</a>'
                '<a href="/files/xml_usc26.zip">Title 26 ZIP</a></main></body></html>'
            )
            self._send(200, "text/html", body)
        elif p == "/dig/releases/title-26.html":
            body = (
                '<!doctype html><html><head><title>Title 26</title></head><body>'
                '<main><p>Official Title 26 release notes.</p><a href="/dig/releases/deep.html">Deep</a></main>'
                '<script>const api = "/api/v2/releases.json";</script></body></html>'
            )
            self._send(200, "text/html", body)
        elif p.startswith("/api/brave"):
            if self.headers.get("X-Subscription-Token") != "brave-test-tok":
                self._send(401, "application/json", '{"error":"unauthorized"}')
                return
            body = (
                '{"web":{"results":['
                f'{{"url":"http://{host}/app/collection/USCODE","title":"USCODE Portal","description":"SNIPPET_MUST_NOT_PERSIST"}},'
                '{"url":"http://169.254.169.254/latest/meta-data/","title":"IMDS"},'
                f'{{"url":"http://{host}/download.html","title":"Downloads"}}'
                ']}}'
            )
            self._send(200, "application/json", body)
        elif p.startswith("/api/google"):
            body = (
                '{"items":['
                f'{{"link":"http://{host}/download.html","title":"House Downloads","snippet":"GOOGLE_SNIPPET_DROP"}}'
                ']}'
            )
            self._send(200, "application/json", body)
        elif p.startswith("/api/searxng/search"):
            body = (
                '{"results":['
                f'{{"url":"http://{host}/app/collection/USCODE","title":"USCODE","content":"SEARX_DROP"}}'
                ']}'
            )
            self._send(200, "application/json", body)
        elif p.startswith("/api/searxng-403/search"):
            self._send(403, "text/plain", "json format disabled")
        else:
            self._send(404, "text/plain", "not found")

    def _send(self, code, ct, body, extra=None):
        raw = body.encode("utf-8")
        self.send_response(code)
        self.send_header("Content-Type", ct)
        self.send_header("Content-Length", str(len(raw)))
        for k, v in (extra or {}).items():
            self.send_header(k, v)
        self.end_headers()
        self.wfile.write(raw)

srv = ReusableServer(("127.0.0.1", 0), Handler)
with open(port_file, "w", encoding="utf-8") as pf:
    pf.write(str(srv.server_address[1]))
srv.serve_forever()
PY
srv_pid=$!

i=0
while [ ! -s "$port_file" ] && [ "$i" -lt 50 ]; do
  sleep 0.1
  i=$((i + 1))
done
port=$(cat "$port_file")
base="http://127.0.0.1:$port"

# 1. Surface discovery on thin JS shell + RSS + sitemap + -emit-toml + -features
"$T" discover -mode surface -host-interval 1ms "$base/app/collection/USCODE" > "$work/surface.json"
"$T" discover -mode surface -host-interval 1ms -emit-toml "$base/app/collection/USCODE" > "$work/emitted.toml"
"$T" discover -mode surface -host-interval 1ms -features "$base/app/collection/USCODE" > "$work/surface.features.jsonl"

# Verify emitted tided.toml actually syncs cleanly in an isolated dir.
mkdir -p "$work/emitted-proj"
cp "$work/emitted.toml" "$work/emitted-proj/tided.toml"
(cd "$work/emitted-proj" && TIDED_HOME="$work/emitted-home" "$T" sync -once >/dev/null)

# 2. 404 relocation recovery (must not mutate project dir) + null-honest features
mkdir -p "$work/reloc-proj"
(cd "$work/reloc-proj" && "$T" discover -mode relocate -host-interval 1ms "$base/download/download.shtml" > "$work/relocate.json")
(cd "$work/reloc-proj" && "$T" discover -mode relocate -host-interval 1ms -features "$base/download/download.shtml" > "$work/relocate.features.jsonl")
if [ -n "$(ls -A "$work/reloc-proj")" ]; then
  echo "FAIL: discover mutated project directory" >&2
  exit 1
fi

# 3. Goal-directed bounded dig
: > "$hits_file"
"$T" discover -mode dig -host-interval 1ms -max-depth 2 -max-pages 3 -max-sitemaps 0 -match "release|title-26" "$base/dig/index.html" > "$work/dig.json"

# 4. External driver fail-closed + custom isolated external driver
if "$T" discover -driver missing-disc "$base/download.html" >/dev/null 2>&1; then
  echo "FAIL: missing external discovery driver did not fail closed" >&2
  exit 1
fi

cat > "$work/fake-discover-driver.sh" <<'DRV'
#!/bin/sh
if [ -n "${TIDED_HOME:-}" ] || [ -n "${HOME:-}" ] || [ -n "${TIDED_SEARCH_BRAVE_API_KEY:-}" ]; then
  echo "LEAKED_ENV" >&2
  exit 99
fi
if [ -n "$(ls -A .)" ]; then
  echo "NON_EMPTY_WORKDIR" >&2
  exit 98
fi
cat >/dev/null
printf '{"schema":"tided.discovery/v1","mode":"surface","seed_urls":["http://127.0.0.1/"],"driver":"custom-disc","robots":{"origin":"http://127.0.0.1","allowed":true,"crawl_delay_ms":0,"sitemaps":[]},"diagnosis":{"initial_status":200},"candidates":[],"relocation_candidates":[],"api_hints":[],"escalation_hints":[],"nodes":[],"edges":[],"limits_hit":[]}\n'
DRV
chmod +x "$work/fake-discover-driver.sh"
TIDED_SEARCH_BRAVE_API_KEY="brave-test-tok" \
TIDED_DRIVER_CUSTOM_DISC="$work/fake-discover-driver.sh" \
  "$T" discover -driver custom-disc "$base/download.html" > "$work/external.json"

# 5. BYOK ephemeral seed search (R-51): Brave, Google CSE, SearXNG (200 + 403), and template external adapter
# First prove local SearXNG drops 127.0.0.1 seed targets by default (without TIDED_SEARCH_ALLOW_LOCAL=1).
if TIDED_SEARCH_SEARXNG_URL="$base/api/searxng" \
  "$T" discover -query "us code" -search searxng -host-interval 1ms >/dev/null 2>&1; then
  echo "FAIL: local SearXNG admitted loopback seed without TIDED_SEARCH_ALLOW_LOCAL=1" >&2
  exit 1
fi

TIDED_SEARCH_ALLOW_LOCAL=1 \
TIDED_SEARCH_BRAVE_API_KEY="brave-test-tok" \
TIDED_SEARCH_BRAVE_URL="$base/api/brave" \
  "$T" discover -query "us code title 26" -search brave -search-only > "$work/search-brave-only.json"

TIDED_SEARCH_ALLOW_LOCAL=1 \
TIDED_SEARCH_BRAVE_API_KEY="brave-test-tok" \
TIDED_SEARCH_BRAVE_URL="$base/api/brave" \
  "$T" discover -query "us code title 26" -search brave -host-interval 1ms > "$work/search-brave-discover.json"

TIDED_SEARCH_ALLOW_LOCAL=1 \
TIDED_SEARCH_BRAVE_API_KEY="brave-test-tok" \
TIDED_SEARCH_BRAVE_URL="$base/api/brave" \
  "$T" discover -query "us code title 26" -search brave -host-interval 1ms -emit-toml > "$work/search-emitted.toml"

mkdir -p "$work/search-emitted-proj"
cp "$work/search-emitted.toml" "$work/search-emitted-proj/tided.toml"
(cd "$work/search-emitted-proj" && TIDED_HOME="$work/search-emitted-home" "$T" sync -once >/dev/null)

# Prove search API key never enters discover-worker even when -query and -driver run together.
TIDED_SEARCH_ALLOW_LOCAL=1 \
TIDED_SEARCH_BRAVE_API_KEY="brave-test-tok" \
TIDED_SEARCH_BRAVE_URL="$base/api/brave" \
TIDED_DRIVER_CUSTOM_DISC="$work/fake-discover-driver.sh" \
  "$T" discover -query "us code title 26" -search brave -driver custom-disc > "$work/search-isolated-driver.json"

TIDED_SEARCH_ALLOW_LOCAL=1 \
TIDED_SEARCH_GOOGLE_API_KEY="google-test-key" \
TIDED_SEARCH_GOOGLE_CX="google-test-cx" \
TIDED_SEARCH_GOOGLE_URL="$base/api/google" \
  "$T" discover -query "us code downloads" -search google -search-only > "$work/search-google-only.json"

TIDED_SEARCH_ALLOW_LOCAL=1 \
TIDED_SEARCH_SEARXNG_URL="$base/api/searxng" \
  "$T" discover -query "us code" -search searxng -search-only > "$work/search-searxng-only.json"

if TIDED_SEARCH_SEARXNG_URL="$base/api/searxng-403" \
  "$T" discover -query "us code" -search searxng -search-only >/dev/null 2>&1; then
  echo "FAIL: SearXNG HTTP 403 did not fail closed" >&2
  exit 1
fi

TIDED_SEARCH_ALLOW_LOCAL=1 \
TIDED_SEARCH_TEMPLATE="$PWD/examples/crawler-core-template/search/template-search.sh" \
TIDED_SEARCH_TEMPLATE_SEED_URLS="$base/download.html,http://169.254.169.254/latest/meta-data/" \
  "$T" discover -query "us code" -search template -search-only > "$work/search-template-only.json"

# 6. Atomic -mode probe (strictly 1 robots + 1 target GET) and stateless Graphula piping
: > "$hits_file"
"$T" discover -mode probe -host-interval 1ms "$base/app/collection/USCODE" > "$work/probe-spa.json"
cp "$hits_file" "$work/probe-hits.log"
"$T" discover -mode probe -host-interval 1ms -features "$base/download/download.shtml" > "$work/probe-404.features.jsonl"

if [ -n "${TIDED_REAL_GRAPHULA_BIN:-}" ] && [ -x "${TIDED_REAL_GRAPHULA_BIN:-}" ]; then
  "$T" gate -input "$work/probe-404.features.jsonl" \
    -graph "$PWD/examples/policy-gate/discovery-escalation.graphula.json" \
    -bin "$TIDED_REAL_GRAPHULA_BIN" -output action > "$work/probe-404.gate.json"
  "$T" discover -mode probe -host-interval 1ms -features "$base/app/collection/USCODE" \
    | "$T" gate -input - \
      -graph "$PWD/examples/policy-gate/discovery-escalation.graphula.json" \
      -bin "$TIDED_REAL_GRAPHULA_BIN" -output action > "$work/probe-spa.gate.json"
fi

python3 - "$work" "$base" "$hits_file" <<'PY'
import json, os, sys

work, base, hits_file = sys.argv[1], sys.argv[2], sys.argv[3]

surface = json.load(open(os.path.join(work, "surface.json")))
assert surface["schema"] == "tided.discovery/v1", surface
assert surface["diagnosis"]["thin_spa_shell"] is True, surface["diagnosis"]
assert surface["diagnosis"]["static_link_count"] == 0, surface["diagnosis"]
assert surface["candidates"][0]["url"] == base + "/rss/uscode.xml", surface["candidates"]
assert surface["candidates"][0]["recommended_shape"] == "feed", surface["candidates"][0]
assert surface["candidates"][0]["last_modified_supported"] is True, surface["candidates"][0]
assert any(h["url"] == base + "/api/v1/collections/USCODE.json" for h in surface["api_hints"]), surface["api_hints"]
assert "use_discovered_feed" in surface["escalation_hints"], surface["escalation_hints"]

sfeat = json.loads(open(os.path.join(work, "surface.features.jsonl")).read().strip())
assert sfeat["circumstances"]["thin_spa_shell"] == "true", sfeat
assert sfeat["params"]["feed_count"] == "1", sfeat

reloc = json.load(open(os.path.join(work, "relocate.json")))
assert reloc["diagnosis"]["initial_status"] == 404, reloc["diagnosis"]
assert reloc["relocation_candidates"][0]["candidate_url"] == base + "/download.html", reloc["relocation_candidates"]
assert "basename_stem_match" in reloc["relocation_candidates"][0]["match_signals"], reloc["relocation_candidates"][0]

rfeat = json.loads(open(os.path.join(work, "relocate.features.jsonl")).read().strip())
assert rfeat["params"]["http_status"] == "404", rfeat
assert rfeat["params"]["js_api_hint_count"] is None, rfeat

dig = json.load(open(os.path.join(work, "dig.json")))
hits = [line.strip() for line in open(hits_file).read().splitlines() if line.strip()]
assert "/private/secret-release.html" not in hits, hits
assert "/dig/noise-1.html" not in hits and "/dig/noise-2.html" not in hits, hits
assert "/files/xml_usc26.zip" not in hits, hits
assert len(dig["nodes"]) == 3, dig["nodes"]
assert "max_pages" in dig["limits_hit"] and "off_host_skipped" in dig["limits_hit"], dig["limits_hit"]
assert any(c["url"] == base + "/files/xml_usc26.zip" and c["kind"] == "raw_artifact" for c in dig["candidates"]), dig["candidates"]
assert any(h["url"] == base + "/api/v2/releases.json" for h in dig["api_hints"]), dig["api_hints"]

ext = json.load(open(os.path.join(work, "external.json")))
assert ext["schema"] == "tided.discovery/v1" and ext["driver"] == "custom-disc", ext

brave_only_raw = open(os.path.join(work, "search-brave-only.json")).read()
assert "SNIPPET_MUST_NOT_PERSIST" not in brave_only_raw, brave_only_raw
brave_only = json.loads(brave_only_raw)
assert brave_only["schema"] == "tided.search/v1" and brave_only["provider"] == "brave", brave_only
assert brave_only["filtered_out"] == 1 and len(brave_only["results"]) == 2, brave_only

brave_disc = json.load(open(os.path.join(work, "search-brave-discover.json")))
assert brave_disc["search"]["provider"] == "brave" and brave_disc["search"]["filtered_out"] == 1, brave_disc["search"]
cand_urls = {c["url"] for c in brave_disc["candidates"]}
assert base + "/rss/uscode.xml" in cand_urls and base + "/download.html" in cand_urls, cand_urls

search_iso = json.load(open(os.path.join(work, "search-isolated-driver.json")))
assert search_iso["search"]["provider"] == "brave" and search_iso["driver"] == "custom-disc", search_iso

google_only_raw = open(os.path.join(work, "search-google-only.json")).read()
assert "GOOGLE_SNIPPET_DROP" not in google_only_raw, google_only_raw
google_only = json.loads(google_only_raw)
assert google_only["provider"] == "google" and google_only["results"][0]["url"] == base + "/download.html", google_only

searx_only_raw = open(os.path.join(work, "search-searxng-only.json")).read()
assert "SEARX_DROP" not in searx_only_raw, searx_only_raw
searx_only = json.loads(searx_only_raw)
assert searx_only["provider"] == "searxng" and searx_only["results"][0]["url"] == base + "/app/collection/USCODE", searx_only

tpl_only = json.load(open(os.path.join(work, "search-template-only.json")))
assert tpl_only["provider"] == "template" and tpl_only["filtered_out"] == 1 and len(tpl_only["results"]) == 1, tpl_only
assert tpl_only["results"][0]["url"] == base + "/download.html", tpl_only

probe_spa = json.load(open(os.path.join(work, "probe-spa.json")))
probe_hits = [line.strip() for line in open(os.path.join(work, "probe-hits.log")).read().splitlines() if line.strip()]
assert probe_spa["mode"] == "probe" and probe_spa["robots"]["outcome"] == "explicit_allow", probe_spa["robots"]
assert "/sitemap_index.xml" not in probe_hits and "/rss/uscode.xml" not in probe_hits, probe_hits
assert probe_hits == ["/robots.txt", "/app/collection/USCODE"], probe_hits

p404_gate_path = os.path.join(work, "probe-404.gate.json")
if os.path.exists(p404_gate_path):
    g404 = json.load(open(p404_gate_path))
    assert g404["items"][0]["outputs"]["action"]["sym"] == "run_relocate", g404
    gspa = json.load(open(os.path.join(work, "probe-spa.gate.json")))
    assert gspa["items"][0]["outputs"]["action"]["sym"] == "adopt_feed", gspa
    print("discovery: real graphula probe->gate escalation verified")

print("discovery: atomic probe, surface, relocate, bounded dig, BYOK seed search (R-51), and isolated external drivers verified")
PY

echo "M2.8: met"
