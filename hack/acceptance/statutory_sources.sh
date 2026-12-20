#!/bin/sh
# Offline synthetic fixture acceptance proof for statutory/regulatory discovery monitoring:
#   1. Initial `tided sync -once` + `tided status -json` (versions=1, content_sha256, resolved .zip URL)
#   2. Conditional GET (`If-None-Match` / `If-Modified-Since` -> HTTP 304) preserves versions=1 and hash
#   3. Cosmetic HTML chrome edit (HTTP 200) keeps versions=1 and identical content_sha256
#   4. Adding a new release .zip link bumps versions=2, updates content_sha256 and changed_since
#   5. HTTP 503 marks stale=true, preserves last-good snapshot, and records error cleanly
#   6. Oversized response exceeding `[budget] bytes_per_fetch` fails closed cleanly with stale=true
#   7. `robots.txt` disallow fails closed cleanly with stale=true and preserves prior snapshot
#   8. Healthy HTTP 304 revalidation clears errors/stale and `tided mcp` serves bounded reads
set -eu
cd "$(dirname "$0")/../.."

work=$(mktemp -d)
export TIDED_HOME="$work/home"
export TIDED_ALLOW_LOOPBACK=1
cleanup() {
  if [ -n "${httpd:-}" ]; then
    kill "$httpd" 2>/dev/null || true
    wait "$httpd" 2>/dev/null || true
  fi
  rm -rf "$work"
}
trap cleanup EXIT

CGO_ENABLED=0 go build -o "$work/tided" ./cmd/tided
T="$work/tided"

# Start a stateful local HTTP fixture server on an ephemeral 127.0.0.1 port.
python3 - "$work" <<'PY' &
import http.server, json, os, sys

work = sys.argv[1]
state_path = os.path.join(work, "fixture-state.json")
log_path = os.path.join(work, "requests.jsonl")
port_path = os.path.join(work, "port")

class Handler(http.server.BaseHTTPRequestHandler):
    def log_message(self, fmt, *args):
        pass

    def _state(self):
        with open(state_path, "r", encoding="utf-8") as f:
            return json.load(f)

    def _record(self, status):
        rec = {
            "path": self.path,
            "inm": self.headers.get("If-None-Match", ""),
            "ims": self.headers.get("If-Modified-Since", ""),
            "status": status,
        }
        with open(log_path, "a", encoding="utf-8") as f:
            f.write(json.dumps(rec) + "\n")

    def do_GET(self):
        st = self._state()
        if self.path == "/robots.txt":
            body = st.get("robots", "User-agent: *\nAllow: /\n").encode("utf-8")
            self._record(200)
            self.send_response(200)
            self.send_header("Content-Type", "text/plain")
            self.send_header("Content-Length", str(len(body)))
            self.end_headers()
            self.wfile.write(body)
            return

        if self.path == "/download/index.html":
            status = int(st.get("status", 200))
            etag = st.get("etag", "")
            last_mod = st.get("last_modified", "")
            inm = self.headers.get("If-None-Match", "")
            if status == 200 and etag and inm == etag:
                self._record(304)
                self.send_response(304)
                self.send_header("ETag", etag)
                if last_mod:
                    self.send_header("Last-Modified", last_mod)
                self.end_headers()
                return
            body = st.get("html", "").encode("utf-8")
            self._record(status)
            self.send_response(status)
            self.send_header("Content-Type", "text/html; charset=utf-8")
            if status == 200 and etag:
                self.send_header("ETag", etag)
            if status == 200 and last_mod:
                self.send_header("Last-Modified", last_mod)
            self.send_header("Content-Length", str(len(body)))
            self.end_headers()
            self.wfile.write(body)
            return

        self._record(404)
        self.send_response(404)
        self.end_headers()

with open(state_path, "w", encoding="utf-8") as f:
    json.dump({"status": 200, "robots": "User-agent: *\nAllow: /\n", "html": "", "etag": "", "last_modified": ""}, f)

srv = http.server.HTTPServer(("127.0.0.1", 0), Handler)
with open(port_path, "w", encoding="utf-8") as f:
    f.write(str(srv.server_address[1]))
srv.serve_forever()
PY
httpd=$!

i=0
while [ ! -s "$work/port" ]; do
  i=$((i + 1))
  if [ "$i" -gt 50 ]; then
    echo "statutory_sources: fixture server did not bind a port" >&2
    exit 1
  fi
  sleep 0.1
done
port=$(cat "$work/port")

mkdir -p "$work/proj"
cat > "$work/proj/tided.toml" <<EOF
[project]
name = "statutory-fixture"

[[module]]
name = "downloads"
source = "http://127.0.0.1:${port}/download/index.html"
shape = "links"
schedule = "24h"

[budget]
bytes_per_fetch = "4KB"
bytes_per_read = "64KB"
tokens_per_read = 8000
tokens_per_day = 400000
EOF

python3 - "$work" "$T" "$port" <<'PY'
import hashlib, json, os, subprocess, sys

work, tided_bin, port = sys.argv[1], sys.argv[2], sys.argv[3]
proj_dir = os.path.join(work, "proj")
state_path = os.path.join(work, "fixture-state.json")
log_path = os.path.join(work, "requests.jsonl")
base_url = f"http://127.0.0.1:{port}"

def write_fixture(status=200, html="", robots="User-agent: *\nAllow: /\n", etag="", last_modified=""):
    with open(state_path, "w", encoding="utf-8") as f:
        json.dump({
            "status": status,
            "html": html,
            "robots": robots,
            "etag": etag,
            "last_modified": last_modified,
        }, f)

def read_requests():
    if not os.path.exists(log_path):
        return []
    with open(log_path, "r", encoding="utf-8") as f:
        return [json.loads(line) for line in f if line.strip()]

def run_tided(*args, expect_ok=True):
    res = subprocess.run(
        [tided_bin, *args],
        cwd=proj_dir,
        capture_output=True,
        text=True,
    )
    if expect_ok and res.returncode != 0:
        raise AssertionError(f"tided {args} failed (exit {res.returncode}):\nstdout: {res.stdout}\nstderr: {res.stderr}")
    if not expect_ok and res.returncode == 0:
        raise AssertionError(f"tided {args} unexpectedly succeeded:\nstdout: {res.stdout}")
    return res

def get_status():
    raw = run_tided("status", "-json", "-project", "statutory-fixture").stdout
    data = json.loads(raw)
    assert isinstance(data, list) and len(data) == 1, f"unexpected status json: {raw}"
    return data[0]

def read_module(max_bytes=0):
    args = ["read", "downloads", "-project", "statutory-fixture"]
    if max_bytes > 0:
        args += ["-max-bytes", str(max_bytes)]
    return json.loads(run_tided(*args).stdout)

html_v1 = """<!doctype html>
<html>
<head><title>Title 26 Downloads</title></head>
<body>
  <div class="banner">Notice: generated 2026-11-30 08:00 UTC</div>
  <main>
    <ul>
      <li><a href="releasepoints/us/pl/118/274/xml_usc26@118-274.zip">Title 26 XML (Pub. L. 118-274)</a></li>
      <li><a href="/classification/tables.html">Classification Tables</a></li>
    </ul>
  </main>
  <footer>Release portal v1</footer>
</body>
</html>"""

html_v1_chrome = """<!doctype html>
<html>
<head><title>Title 26 Downloads — Maintenance Window</title></head>
<body>
  <header class="alert">Maintenance banner updated 2026-12-01 09:30 UTC!</header>
  <section>
    <p>Cosmetic announcement outside all hyperlinks.</p>
    <a href="/classification/tables.html">Classification   Tables</a>
    <a href="releasepoints/us/pl/118/274/xml_usc26@118-274.zip#top">  Title 26 XML (Pub. L. 118-274)  </a>
  </section>
  <footer>Release portal v2 — build 409</footer>
</body>
</html>"""

html_v2 = html_v1_chrome.replace(
    "</section>",
    '<a href="releasepoints/us/pl/119/120/xml_usc26@119-120.zip">Title 26 XML (Pub. L. 119-120)</a></section>',
)

# 1. Initial sync -once + status -json + read
write_fixture(status=200, html=html_v1, etag='"v1"', last_modified="Mon, 30 Nov 2026 08:00:00 GMT")
run_tided("sync", "-once")
s1 = get_status()
env1 = read_module()
want_sha1 = hashlib.sha256(env1["content"].encode("utf-8")).hexdigest()
assert s1["name"] == "downloads", s1
assert s1["uri"] == "tided://statutory-fixture/downloads/index", s1
assert s1["shape"] == "links", s1
assert s1["versions"] == 1, s1
assert not s1["stale"], s1
assert s1["fresh_as_of"], s1
assert s1["changed_since"] == "", s1
assert s1["errors"] == [], s1
assert s1["content_sha256"] == want_sha1, (s1["content_sha256"], want_sha1)
assert s1["bytes"] == len(env1["content"].encode("utf-8")), s1
want_zip1 = f"{base_url}/download/releasepoints/us/pl/118/274/xml_usc26@118-274.zip\tTitle 26 XML (Pub. L. 118-274)"
assert want_zip1 in env1["content"], env1["content"]

# 2. Conditional GET (HTTP 304 Not Modified) -> preserves versions=1, changed_since="", content_sha256
run_tided("fetch", "-project", "statutory-fixture", "-force")
reqs_304 = [r for r in read_requests() if r["path"] == "/download/index.html"]
assert reqs_304[-1]["status"] == 304, reqs_304[-1]
assert reqs_304[-1]["inm"] == '"v1"' and reqs_304[-1]["ims"] == "Mon, 30 Nov 2026 08:00:00 GMT", reqs_304[-1]
s_304 = get_status()
assert s_304["versions"] == 1, s_304
assert s_304["content_sha256"] == want_sha1, s_304
assert s_304["changed_since"] == "", s_304
assert s_304["stale"] is False, s_304
assert s_304["errors"] == [], s_304

# 3. Chrome-only HTML edit (new ETag -> HTTP 200) -> versions stays 1 and content_sha256 identical
write_fixture(status=200, html=html_v1_chrome, etag='"v1-chrome"', last_modified="Tue, 01 Dec 2026 09:30:00 GMT")
run_tided("fetch", "-project", "statutory-fixture", "-force")
s_chrome = get_status()
assert s_chrome["versions"] == 1, s_chrome
assert s_chrome["content_sha256"] == want_sha1, s_chrome
assert s_chrome["changed_since"] == "", s_chrome
assert s_chrome["stale"] is False, s_chrome
assert s_chrome["errors"] == [], s_chrome

# 4. Adding a new release .zip link -> versions=2, new content_sha256, changed_since set
write_fixture(status=200, html=html_v2, etag='"v2"', last_modified="Wed, 02 Dec 2026 10:00:00 GMT")
run_tided("fetch", "-project", "statutory-fixture", "-force")
s2 = get_status()
env2 = read_module()
want_sha2 = hashlib.sha256(env2["content"].encode("utf-8")).hexdigest()
assert s2["versions"] == 2, s2
assert s2["content_sha256"] == want_sha2 and want_sha2 != want_sha1, s2
assert s2["changed_since"] != "", s2
assert s2["stale"] is False, s2
assert s2["errors"] == [], s2
want_zip2 = f"{base_url}/download/releasepoints/us/pl/119/120/xml_usc26@119-120.zip\tTitle 26 XML (Pub. L. 119-120)"
assert want_zip2 in env2["content"], env2["content"]

# 5. HTTP 503 marks stale=true, preserves last-good snapshot, and records error cleanly
write_fixture(status=503, html="service unavailable")
run_tided("fetch", "-project", "statutory-fixture", "-force", expect_ok=False)
s_503 = get_status()
assert s_503["stale"] is True, s_503
assert s_503["versions"] == 2, s_503
assert s_503["content_sha256"] == want_sha2, s_503
assert s_503["fresh_as_of"] == s2["fresh_as_of"], s_503
assert len(s_503["errors"]) == 1 and "503" in s_503["errors"][0], s_503["errors"]

# 6. Oversized response exceeding bytes_per_fetch (4KB) fails closed cleanly with stale=true
oversized_html = "<html><body>" + ("x" * 8192) + '<a href="big.zip">Big</a></body></html>'
write_fixture(status=200, html=oversized_html, etag='"v2-oversized"')
run_tided("fetch", "-project", "statutory-fixture", "-force", expect_ok=False)
s_over = get_status()
assert s_over["stale"] is True, s_over
assert s_over["versions"] == 2, s_over
assert s_over["content_sha256"] == want_sha2, s_over
assert s_over["fresh_as_of"] == s2["fresh_as_of"], s_over
assert any("bytes_per_fetch" in e for e in s_over["errors"]), s_over["errors"]

# 7. robots.txt disallow fails closed cleanly with stale=true and preserves prior snapshot
write_fixture(status=200, html=html_v2, robots="User-agent: *\nDisallow: /download/\n", etag='"v2"')
run_tided("fetch", "-project", "statutory-fixture", "-force", expect_ok=False)
s_rob = get_status()
assert s_rob["stale"] is True, s_rob
assert s_rob["versions"] == 2, s_rob
assert s_rob["content_sha256"] == want_sha2, s_rob
assert any("robots.txt" in e for e in s_rob["errors"]), s_rob["errors"]

# 8. Restore healthy fixture (ETag="v2" -> HTTP 304) and confirm errors/stale clear cleanly
write_fixture(status=200, html=html_v2, robots="User-agent: *\nAllow: /\n", etag='"v2"', last_modified="Wed, 02 Dec 2026 10:00:00 GMT")
run_tided("fetch", "-project", "statutory-fixture", "-force")
reqs_all = read_requests()
dl_reqs = [r for r in reqs_all if r["path"] == "/download/index.html"]
assert dl_reqs[-1]["status"] == 304, dl_reqs[-1]
assert all(r["inm"] == "" and r["ims"] == "" for r in reqs_all if r["path"] == "/robots.txt"), reqs_all
s_clean = get_status()
assert s_clean["versions"] == 2 and s_clean["errors"] == [] and s_clean["stale"] is False, s_clean

# 9. tided mcp bounded freshness envelope (resources/read and bounded tided_read tool)
proc = subprocess.Popen(
    [tided_bin, "mcp"],
    cwd=proj_dir,
    stdin=subprocess.PIPE,
    stdout=subprocess.PIPE,
    stderr=subprocess.DEVNULL,
    text=True,
)
def send(obj):
    proc.stdin.write(json.dumps(obj) + "\n")
    proc.stdin.flush()
def recv():
    line = proc.stdout.readline()
    assert line, "MCP server closed stdout unexpectedly"
    return json.loads(line)

send({"jsonrpc": "2.0", "id": 1, "method": "initialize", "params": {"protocolVersion": "2025-06-18", "capabilities": {}, "clientInfo": {"name": "statutory-fixture-test", "version": "0"}}})
recv()
send({"jsonrpc": "2.0", "method": "notifications/initialized"})

def unwrap(blocks):
    meta = json.loads(blocks[0]["text"])
    assert meta["framing"] == "delimited" and meta["delimiter_id"], meta
    nonce = meta["delimiter_id"]
    fenced = blocks[1]["text"]
    open_tag = f'<tided-data id="{nonce}">\n'
    close_tag = f'\n</tided-data id="{nonce}">'
    return meta, fenced[fenced.index(open_tag) + len(open_tag):fenced.rindex(close_tag)]

send({"jsonrpc": "2.0", "id": 2, "method": "resources/read", "params": {"uri": "tided://statutory-fixture/downloads/index"}})
res_full = recv()
env_full, body_full = unwrap(res_full["result"]["contents"])
assert env_full["uri"] == "tided://statutory-fixture/downloads/index", env_full
assert env_full["fresh_as_of"] and env_full["changed_since"] and not env_full["stale"], env_full
assert not env_full["truncated"], env_full
assert want_zip2 in body_full, body_full

send({"jsonrpc": "2.0", "id": 3, "method": "tools/call", "params": {"name": "tided_read", "arguments": {"module": "downloads", "max_bytes": 120}}})
res_bounded = recv()
env_bounded, body_bounded = unwrap(res_bounded["result"]["content"])
assert env_bounded["truncated"] is True, env_bounded
assert len(body_bounded.encode("utf-8")) <= 120, body_bounded
assert env_bounded["fresh_as_of"] and env_bounded["changed_since"], env_bounded

proc.stdin.close()
proc.wait(timeout=5)
print("statutory_sources: all 9 offline fixture assertions passed")
PY
