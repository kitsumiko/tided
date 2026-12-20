#!/bin/sh
# Offline synthetic fixture acceptance proof for M2.7 Decoupled Formula Policy Gates:
#   1. Captures four fixture modules via `tided sync -once`:
#      - rich-pkg: capture="package" + tools=["redirect_trace"] (302 -> 200, rich HTML)
#      - thin-spa: shape="components" (thin JS shell with 2 scripts, <12 components)
#      - filtered-lens: shape="components" + parsers=["text","tables"] (scripts lens OFF -> null)
#      - non-html: shape="components" returning application/json (coverage_status="unsupported")
#   2. Verifies `tided features` emits exact string integers and JSON null for unobserved/disabled dimensions
#   3. Verifies `tided features -graph examples/policy-gate/escalation.graphula.json` projects keys strictly
#   4. Verifies `tided gate` fails closed (`errored: graphula binary not installed`) when TIDED_GRAPHULA_BIN=none
#   5. Verifies `tided gate` executes in a stripped-env sandbox (withholding $TIDED_HOME) against an offline stub
#   6. If $TIDED_REAL_GRAPHULA_BIN is set to a compiled graphula binary, validates the example graph and runs
#      real `tided gate` asserting determined (stay_http, escalate_render), unresolved (scripts_count), and outside_scope
set -eu
cd "$(dirname "$0")/../.."
export TIDED_ALLOW_LOOPBACK=1

if [ "${TIDED_CI_SKIP_LOOPBACK:-0}" = "1" ]; then
  echo "formula_gates: skipped under TIDED_CI_SKIP_LOOPBACK=1 (requires loopback HTTP)"
  exit 0
fi

work=$(mktemp -d)
export TIDED_HOME="$work/home"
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
GRAPH="$PWD/examples/policy-gate/escalation.graphula.json"

# Local loopback fixture server serving four distinct page shapes.
cat > "$work/server.py" <<'PY'
import http.server, socketserver, sys

port_file = sys.argv[1]

RICH_HTML = b"""<!doctype html>
<html lang="en">
<head><title>Rich Docs</title></head>
<body>
  <main>
    <h1>Release Notes</h1>
    <p>Paragraph one with structured notes.</p>
    <p>Paragraph two with migration details.</p>
    <ul><li>Item A</li><li>Item B</li><li>Item C</li></ul>
    <a href="/guide">Guide</a>
    <table><thead><tr><th>Version</th><th>Status</th></tr></thead><tbody><tr><td>1.0</td><td>Active</td></tr></tbody></table>
    <script>console.log("ready");</script>
  </main>
</body>
</html>"""

THIN_SPA = b"""<!doctype html>
<html>
<head><title>App</title></head>
<body><div id="root"></div><script src="/app.js"></script><script>mount();</script></body>
</html>"""

NON_HTML = b'{"ok":true,"items":[1,2,3]}'

class Handler(http.server.BaseHTTPRequestHandler):
    def log_message(self, fmt, *args):
        pass
    def do_GET(self):
        if self.path == "/robots.txt":
            self.send_response(200)
            self.send_header("Content-Type", "text/plain")
            self.end_headers()
            self.wfile.write(b"User-agent: *\nAllow: /\n")
            return
        if self.path == "/rich-start":
            self.send_response(302)
            self.send_header("Location", "/rich")
            self.send_header("Set-Cookie", "sid=SECRET_MUST_NOT_LEAK; Path=/")
            self.end_headers()
            return
        if self.path == "/rich" or self.path == "/filtered":
            self.send_response(200)
            self.send_header("Content-Type", "text/html; charset=utf-8")
            self.end_headers()
            self.wfile.write(RICH_HTML)
            return
        if self.path == "/spa":
            self.send_response(200)
            self.send_header("Content-Type", "text/html; charset=utf-8")
            self.end_headers()
            self.wfile.write(THIN_SPA)
            return
        if self.path == "/api.json":
            self.send_response(200)
            self.send_header("Content-Type", "application/json")
            self.end_headers()
            self.wfile.write(NON_HTML)
            return
        self.send_response(404)
        self.end_headers()

with socketserver.TCPServer(("127.0.0.1", 0), Handler) as srv:
    port = srv.server_address[1]
    with open(port_file, "w") as f:
        f.write(str(port))
    srv.serve_forever()
PY

python3 "$work/server.py" "$work/port" &
httpd=$!
i=0
while [ ! -s "$work/port" ]; do
  i=$((i + 1))
  if [ "$i" -gt 100 ]; then
    echo "FAIL: fixture server did not start" >&2
    exit 1
  fi
  sleep 0.05
done
PORT=$(cat "$work/port")

mkdir -p "$work/proj"
cat > "$work/proj/tided.toml" <<EOF
[project]
name = "gatedemo"

[[module]]
name = "rich-pkg"
source = "http://127.0.0.1:$PORT/rich-start"
schedule = "1h"
shape = "components"
capture = "package"
tools = ["redirect_trace"]

[[module]]
name = "thin-spa"
source = "http://127.0.0.1:$PORT/spa"
schedule = "1h"
shape = "components"

[[module]]
name = "filtered-lens"
source = "http://127.0.0.1:$PORT/filtered"
schedule = "1h"
shape = "components"
parsers = ["text", "tables"]

[[module]]
name = "non-html"
source = "http://127.0.0.1:$PORT/api.json"
schedule = "1h"
shape = "components"
EOF

(cd "$work/proj" && "$T" sync -once)

# 1. Full canonical JSONL export (`tided features`)
(cd "$work/proj" && "$T" features) > "$work/features.jsonl"

# 2. Projected JSONL export (`tided features -graph <path>`)
(cd "$work/proj" && "$T" features -graph "$GRAPH") > "$work/projected.jsonl"

python3 - "$work/features.jsonl" "$work/projected.jsonl" "$GRAPH" <<'PY'
import json, sys

with open(sys.argv[1], "r", encoding="utf-8") as f:
    full_rows = {json.loads(line)["id"]: json.loads(line) for line in f if line.strip()}
with open(sys.argv[2], "r", encoding="utf-8") as f:
    proj_rows = {json.loads(line)["id"]: json.loads(line) for line in f if line.strip()}
with open(sys.argv[3], "r", encoding="utf-8") as f:
    graph = json.load(f)

want_ids = {
    "gatedemo/rich-pkg",
    "gatedemo/thin-spa",
    "gatedemo/filtered-lens",
    "gatedemo/non-html",
}
assert set(full_rows.keys()) == want_ids, full_rows.keys()
assert set(proj_rows.keys()) == want_ids, proj_rows.keys()

# Rich package checks
rich = full_rows["gatedemo/rich-pkg"]
assert rich["circumstances"]["coverage_status"] == "complete", rich
assert rich["circumstances"]["redirect_trace_captured"] == "true", rich
assert rich["circumstances"]["representation"] == "http_html", rich
assert rich["params"]["http_status"] == "200", rich
assert rich["params"]["redirect_hops"] == "2", rich
assert rich["params"]["scripts_count"] == "1", rich
assert int(rich["params"]["components_emitted"]) >= 12, rich

# Thin JS shell checks
spa = full_rows["gatedemo/thin-spa"]
assert spa["circumstances"]["coverage_status"] == "complete", spa
assert spa["circumstances"]["redirect_trace_captured"] == "false", spa
assert spa["params"]["redirect_hops"] is None, "redirect_hops must be null when redirect_trace off"
assert spa["params"]["scripts_count"] == "2", spa
assert int(spa["params"]["components_emitted"]) < 12, spa

# Filtered-lens checks: scripts disabled -> scripts_count MUST be null (never "0")
filt = full_rows["gatedemo/filtered-lens"]
assert filt["circumstances"]["coverage_status"] == "complete", filt
assert filt["params"]["tables_count"] == "1", filt
assert filt["params"]["scripts_count"] is None, f"scripts_count must be null when not_requested: {filt}"
assert filt["params"]["frames_count"] is None, f"frames_count must be null when not_requested: {filt}"
assert filt["params"]["redirect_hops"] is None, filt

# Non-HTML checks: unsupported -> all structural counts MUST be null
nonh = full_rows["gatedemo/non-html"]
assert nonh["circumstances"]["coverage_status"] == "unsupported", nonh
assert nonh["params"]["components_emitted"] is None, nonh
assert nonh["params"]["scripts_count"] is None, nonh

# Graph projection checks: keys strictly match graph declarations, null preserved
decl_params = sorted(p["name"] for p in graph["params"])
decl_circs = sorted(c["name"] for c in graph["circumstances"])
for rid, row in proj_rows.items():
    assert sorted(row["params"].keys()) == decl_params, (rid, row["params"])
    assert sorted(row["circumstances"].keys()) == decl_circs, (rid, row["circumstances"])
    for k, v in row["params"].items():
        assert v is None or isinstance(v, str), f"non-string/non-null param {k}={v!r}"
assert proj_rows["gatedemo/filtered-lens"]["params"]["scripts_count"] is None
PY

# 3. Fail-closed check when graphula is absent
if (cd "$work/proj" && TIDED_GRAPHULA_BIN=none "$T" gate -graph "$GRAPH" -output decision) > "$work/absent.out" 2> "$work/absent.err"; then
  echo "FAIL: tided gate succeeded despite TIDED_GRAPHULA_BIN=none" >&2
  exit 1
fi
grep -q "errored: graphula binary not installed" "$work/absent.err"

# 4. Isolated subprocess stub check (verifying $TIDED_HOME withheld & projected stdin delivered)
cat > "$work/fake-graphula.sh" <<'EOF'
#!/bin/sh
set -eu
if [ -n "${TIDED_HOME:-}" ]; then
  echo "FAIL: TIDED_HOME leaked into gate subprocess" >&2
  exit 9
fi
exec python3 -c '
import json, sys
args = sys.argv[1:]
assert args[0] == "batch", args
assert "--input" in args and "-" in args and "--json" in args, args
rows = [json.loads(l) for l in sys.stdin.read().splitlines() if l.strip()]
assert len(rows) == 4, len(rows)
by_id = {r["id"]: r for r in rows}
assert by_id["gatedemo/filtered-lens"]["params"]["scripts_count"] is None
print(json.dumps({
    "schema": "graphula/v1",
    "graph_a_id": "tided-capture-escalation-v1",
    "total_records": len(rows),
    "items": [{"id": r["id"], "outputs": {"decision": {"status": "determined", "type": "sym", "sym": "ok"}}} for r in rows],
}))
' "$@"
EOF
chmod +x "$work/fake-graphula.sh"

(cd "$work/proj" && TIDED_GRAPHULA_BIN="$work/fake-graphula.sh" "$T" gate -graph "$GRAPH" -output decision) > "$work/stub-gate.json"
python3 - "$work/stub-gate.json" <<'PY'
import json, sys
doc = json.load(open(sys.argv[1], "r", encoding="utf-8"))
assert doc["schema"] == "graphula/v1", doc
assert doc["total_records"] == 4, doc
PY

# 5. Optional real graphula binary end-to-end verification (when TIDED_REAL_GRAPHULA_BIN is supplied)
if [ -n "${TIDED_REAL_GRAPHULA_BIN:-}" ] && [ -x "${TIDED_REAL_GRAPHULA_BIN}" ]; then
  "$TIDED_REAL_GRAPHULA_BIN" validate "$GRAPH" --json > "$work/validate.json"
  (cd "$work/proj" && TIDED_GRAPHULA_BIN="$TIDED_REAL_GRAPHULA_BIN" "$T" gate -graph "$GRAPH" -output decision) > "$work/real-gate.json"
  python3 - "$work/real-gate.json" <<'PY'
import json, sys
doc = json.load(open(sys.argv[1], "r", encoding="utf-8"))
assert doc["schema"] == "graphula/v1", doc
assert doc["total_records"] == 4, doc
items = {it["id"]: it["outputs"]["decision"] for it in doc["items"]}
assert items["gatedemo/rich-pkg"] == {"status": "determined", "type": "sym", "sym": "stay_http"}, items
assert items["gatedemo/thin-spa"] == {"status": "determined", "type": "sym", "sym": "escalate_render"}, items
assert items["gatedemo/filtered-lens"]["status"] == "unresolved", items
assert items["gatedemo/filtered-lens"]["missing"] == "scripts_count", items
assert items["gatedemo/non-html"]["status"] == "outsideScope", items
assert items["gatedemo/non-html"]["boundary"] == "non-HTML or unparsed capture", items
PY
  echo "formula_gates: real graphula e2e verified"
fi

echo "formula_gates: PASS"
