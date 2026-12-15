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
# exit 0 = met.
set -eu
cd "$(dirname "$0")/../.."

work=$(mktemp -d)
export TIDED_HOME="$work/home"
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
if [ -n "${TIDED_HOME:-}" ] || [ -n "${HOME:-}" ]; then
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
TIDED_DRIVER_CUSTOM_DISC="$work/fake-discover-driver.sh" "$T" discover -driver custom-disc "$base/download.html" > "$work/external.json"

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

print("discovery: surface, relocate, bounded dig, and isolated external driver verified")
PY

echo "M2.8: met"
