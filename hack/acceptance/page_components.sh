#!/bin/sh
# Offline synthetic fixture acceptance proof for structural page-component extraction:
#   1. Offline `tided parse` (single file, -only module filter, -jsonl batch, non-HTML unsupported, password value redaction)
#   2. `tided sync -once` on `shape = "components"` (full and filtered `parsers = [...]`)
#   3. `tided read` returns valid `tided.page-components/v1` JSON with exact spans, tables, media, controls, frames, scripts
#   4. Conditional GET (HTTP 304) and forced refetch of identical HTML keep versions=1 and identical content_sha256
#   5. Content update bumps versions=2, updates changed_since, and updates extracted table cells
#   6. `tided mcp` serves bounded JSON reads of the stored structural artifact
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

# --- Part 1: Pure offline `tided parse` checks (zero daemon, zero network) ---
cat > "$work/sample.html" <<'EOF'
<!doctype html>
<html lang="en">
<head><title>Offline Fixture</title><base href="https://catalog.example.org/v1/"></head>
<body>
  <main>
    <h1>Fare &amp; Interior <span>Digest</span></h1>
    <p>Continue with <span>Example</span> <strong>ID</strong></p>
    <figure><img src="img/oak.jpg" alt="Oak room"><figcaption>Nordic oak study</figcaption></figure>
    <table>
      <caption>Route Fares</caption>
      <thead><tr><th>Route</th><th>Fare</th></tr></thead>
      <tbody><tr><td>SLC-TYO</td><td><span>USD</span> <b>612</b></td></tr></tbody>
    </table>
    <iframe src="/embed/login" title="Embedded Login"></iframe>
    <script type="application/ld+json">{"@type":"Article","headline":"Digest"}</script>
    <script>import { load } from "./fares.js"; fetch("https://api.example.org/fares");</script>
  </main>
  <aside role="complementary">
    <p>Sponsored listing</p>
    <input type="password" id="pw" name="pass" value="NEVER_LEAK_THIS_PW">
    <label for="pw">Passphrase</label>
  </aside>
</body>
</html>
EOF

"$T" parse -url "https://origin.example.org/page" "$work/sample.html" > "$work/parsed.json"
"$T" parse -url "https://origin.example.org/page" -only "text,tables,media" "$work/sample.html" > "$work/filtered.json"
"$T" parse -jsonl -url "https://origin.example.org/page" "$work/sample.html" "$work/sample.html" > "$work/batch.jsonl"
printf '{"status":"ok"}' | "$T" parse -content-type "application/json" - > "$work/nonhtml.json"

python3 - "$work/parsed.json" "$work/filtered.json" "$work/batch.jsonl" "$work/nonhtml.json" <<'PY'
import json, sys

with open(sys.argv[1], "r", encoding="utf-8") as f:
    raw_text = f.read()
assert "NEVER_LEAK_THIS_PW" not in raw_text, "password value leaked into parsed JSON"
doc = json.loads(raw_text)
assert doc["schema"] == "tided.page-components/v1", doc["schema"]
assert doc["input"]["effective_base_url"] == "https://catalog.example.org/v1/"
assert len(doc["tables"]) == 1 and doc["tables"][0]["rows"][0][1] == "USD 612", doc["tables"]
assert len(doc["media"]) == 1 and doc["media"][0]["caption"] == "Nordic oak study", doc["media"]
assert len(doc["frames"]) == 1 and doc["frames"][0]["content_coverage"] == "unavailable_static_html", doc["frames"]
assert len(doc["controls"]) == 1 and doc["controls"][0]["form_association"] == "none" and doc["controls"][0]["value_redacted"] is True, doc["controls"]
assert len(doc["scripts"]) == 2 and doc["scripts"][0]["kind"] == "data_block" and doc["scripts"][1]["static_syntax"]["imports"] == ["./fares.js"], doc["scripts"]

with open(sys.argv[2], "r", encoding="utf-8") as f:
    filt = json.load(f)
assert filt["coverage"]["controls"] == "not_requested"
assert filt["coverage"]["scripts"] == "not_requested"
assert len(filt["tables"]) == 1 and len(filt["media"]) == 1

with open(sys.argv[3], "r", encoding="utf-8") as f:
    lines = [l for l in f.read().splitlines() if l.strip()]
assert len(lines) == 2 and json.loads(lines[0]) == json.loads(lines[1])

with open(sys.argv[4], "r", encoding="utf-8") as f:
    nonhtml = json.load(f)
assert nonhtml["coverage"]["status"] == "unsupported"
assert nonhtml["components"] == []
PY

if [ "${TIDED_CI_SKIP_LOOPBACK:-0}" = "1" ]; then
  echo "page_components: offline parse checks passed (loopback HTTP/MCP skipped under TIDED_CI_SKIP_LOOPBACK=1)"
  exit 0
fi

# --- Part 2: End-to-end keeper `shape = "components"` + HTTP 304 + MCP read ---
python3 - "$work" <<'PY' &
import http.server, json, os, sys

work = sys.argv[1]
state_path = os.path.join(work, "state.json")
port_path = os.path.join(work, "port")

class Handler(http.server.BaseHTTPRequestHandler):
    def log_message(self, fmt, *args):
        pass

    def _state(self):
        with open(state_path, "r", encoding="utf-8") as f:
            return json.load(f)

    def do_GET(self):
        st = self._state()
        if self.path == "/robots.txt":
            body = b"User-agent: *\nAllow: /\n"
            self.send_response(200)
            self.send_header("Content-Type", "text/plain")
            self.send_header("Content-Length", str(len(body)))
            self.end_headers()
            self.wfile.write(body)
            return
        if self.path == "/fares":
            etag = st.get("etag", "")
            if etag and self.headers.get("If-None-Match", "") == etag:
                self.send_response(304)
                self.send_header("ETag", etag)
                self.end_headers()
                return
            body = st["html"].encode("utf-8")
            self.send_response(200)
            self.send_header("Content-Type", "text/html; charset=utf-8")
            if etag:
                self.send_header("ETag", etag)
            self.send_header("Content-Length", str(len(body)))
            self.end_headers()
            self.wfile.write(body)
            return
        self.send_response(404)
        self.end_headers()

srv = http.server.ThreadingHTTPServer(("127.0.0.1", 0), Handler)
with open(port_path, "w", encoding="utf-8") as f:
    f.write(str(srv.server_address[1]))
srv.serve_forever()
PY
httpd=$!

python3 - "$work/sample.html" "$work/state.json" <<'PY'
import json, sys
html = open(sys.argv[1], "r", encoding="utf-8").read()
with open(sys.argv[2], "w", encoding="utf-8") as f:
    json.dump({"etag": '"v1"', "html": html}, f)
PY

i=0
while [ ! -s "$work/port" ]; do
  i=$((i + 1))
  [ "$i" -lt 100 ] || { echo "FAIL: fixture httpd did not start" >&2; exit 1; }
  sleep 0.05
done
port=$(cat "$work/port")

mkdir -p "$work/proj"
cat > "$work/proj/tided.toml" <<EOF
[project]
name = "components-gate"

[budget]
bytes_per_fetch = "2MB"
bytes_per_read = "128KB"
tokens_per_read = 16000
tokens_per_day = 200000

[[module]]
name = "full"
source = "http://127.0.0.1:$port/fares"
schedule = "1h"
shape = "components"
host_interval = "5ms"

[[module]]
name = "tables-only"
source = "http://127.0.0.1:$port/fares"
schedule = "1h"
shape = "components"
parsers = ["text", "tables", "media"]
host_interval = "5ms"
EOF

# 1. Baseline sync
(cd "$work/proj" && "$T" sync -once >/dev/null)
"$T" status -project components-gate -json > "$work/status1.json"
"$T" read full -project components-gate -max-bytes 65536 > "$work/read1.json"
"$T" read tables-only -project components-gate -max-bytes 65536 > "$work/read1_filt.json"

python3 - "$work/status1.json" "$work/read1.json" "$work/read1_filt.json" <<'PY'
import json, sys
st = {m["name"]: m for m in json.load(open(sys.argv[1], "r", encoding="utf-8"))}
assert st["full"]["versions"] == 1 and st["full"]["stale"] is False and st["full"]["errors"] == []
assert st["tables-only"]["versions"] == 1 and st["tables-only"]["content_sha256"] != st["full"]["content_sha256"]

env = json.load(open(sys.argv[2], "r", encoding="utf-8"))
assert env["content_type"] == "application/json" and env["truncated"] is False
assert "NEVER_LEAK_THIS_PW" not in env["content"]
doc = json.loads(env["content"])
assert doc["schema"] == "tided.page-components/v1"
assert doc["input"]["representation"] == "http_html"
assert doc["tables"][0]["rows"][0][1] == "USD 612"

env_f = json.load(open(sys.argv[3], "r", encoding="utf-8"))
doc_f = json.loads(env_f["content"])
assert doc_f["coverage"]["controls"] == "not_requested"
assert doc_f["coverage"]["scripts"] == "not_requested"
assert len(doc_f["tables"]) == 1
PY

# 2. HTTP 304 conditional refetch + forced identical-body refetch must NOT bump versions
"$T" fetch -project components-gate -force >/dev/null
python3 - "$work/sample.html" "$work/state.json" <<'PY'
import json, sys
html = open(sys.argv[1], "r", encoding="utf-8").read()
with open(sys.argv[2], "w", encoding="utf-8") as f:
    json.dump({"etag": '"v1-changed-etag-same-body"', "html": html}, f)
PY
"$T" fetch -project components-gate -force >/dev/null
"$T" status -project components-gate -json > "$work/status2.json"

python3 - "$work/status1.json" "$work/status2.json" <<'PY'
import json, sys
s1 = {m["name"]: m for m in json.load(open(sys.argv[1], "r", encoding="utf-8"))}
s2 = {m["name"]: m for m in json.load(open(sys.argv[2], "r", encoding="utf-8"))}
for name in ("full", "tables-only"):
    assert s2[name]["versions"] == 1, f"{name} bumped version on identical HTML"
    assert s2[name]["content_sha256"] == s1[name]["content_sha256"]
    assert s2[name]["changed_since"] == ""
PY

# 3. Genuine table fare update bumps versions=2 and sets changed_since
python3 - "$work/sample.html" "$work/state.json" <<'PY'
import json, sys
html = open(sys.argv[1], "r", encoding="utf-8").read().replace("612", "540")
with open(sys.argv[2], "w", encoding="utf-8") as f:
    json.dump({"etag": '"v2"', "html": html}, f)
PY
"$T" fetch -project components-gate -force >/dev/null
"$T" status -project components-gate -json > "$work/status3.json"
"$T" read full -project components-gate -max-bytes 65536 > "$work/read3.json"

python3 - "$work/status3.json" "$work/read3.json" <<'PY'
import json, sys
s3 = {m["name"]: m for m in json.load(open(sys.argv[1], "r", encoding="utf-8"))}
assert s3["full"]["versions"] == 2 and s3["full"]["changed_since"] != ""
assert s3["tables-only"]["versions"] == 2 and s3["tables-only"]["changed_since"] != ""
doc = json.loads(json.load(open(sys.argv[2], "r", encoding="utf-8"))["content"])
assert doc["tables"][0]["rows"][0][1] == "USD 540"
PY

# 4. Bounded MCP read over stdio
python3 - "$T" "$work/proj" <<'PY'
import json, subprocess, sys

tided_bin, proj_dir = sys.argv[1], sys.argv[2]
proc = subprocess.Popen(
    [tided_bin, "mcp", "-project", "components-gate"],
    cwd=proj_dir,
    stdin=subprocess.PIPE,
    stdout=subprocess.PIPE,
    stderr=subprocess.PIPE,
    text=True,
)
def send(obj):
    proc.stdin.write(json.dumps(obj) + "\n")
    proc.stdin.flush()

send({"jsonrpc": "2.0", "id": 1, "method": "initialize", "params": {
    "protocolVersion": "2025-06-18",
    "capabilities": {},
    "clientInfo": {"name": "page-components-gate", "version": "0.1"},
}})
init_resp = json.loads(proc.stdout.readline())
assert "result" in init_resp, init_resp
send({"jsonrpc": "2.0", "method": "notifications/initialized"})

send({"jsonrpc": "2.0", "id": 2, "method": "tools/call", "params": {
    "name": "tided_read",
    "arguments": {"module": "tables-only", "max_bytes": 32768},
}})
read_resp = json.loads(proc.stdout.readline())
blocks = read_resp["result"]["content"]
env = json.loads(blocks[0]["text"])
assert env["content_type"] == "application/json"
assert env["framing"] == "delimited" and env["delimiter_id"]
nonce = env["delimiter_id"]
fenced = blocks[1]["text"]
open_tag = f'<tided-data id="{nonce}">\n'
close_tag = f'\n</tided-data id="{nonce}">'
raw_doc = fenced[fenced.index(open_tag) + len(open_tag):fenced.rindex(close_tag)]
doc = json.loads(raw_doc)
assert doc["schema"] == "tided.page-components/v1"
assert doc["tables"][0]["rows"][0][1] == "USD 540"

proc.stdin.close()
proc.wait(timeout=10)
assert proc.returncode == 0, proc.stderr.read()
PY

echo "page_components: met"
