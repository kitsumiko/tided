#!/bin/sh
# M1 gate: the mechanical checks of docs/PHASES.md M1.2-a1 and M1.3-a1. The two harness checks
# (M1.3-a2, M1.3-a3) need a model and are recorded as rows in harness/README.md and
# harness/usecases/README.md; this script checks that those rows exist.
#  - two projects declare the same site; one daemon pass fetches it once; each project's MCP read sees it
#  - a folder change shows within its interval
#  - tokens_per_day refuses with the envelope, not an error; another harness is still served
set -eu
cd "$(dirname "$0")/../.."
work=$(mktemp -d)
export TIDED_HOME="$work/home"
export TIDED_ALLOW_LOOPBACK=1
export TIDED_TICK=1s
cleanup() {
  if [ -n "${httpd:-}" ]; then
    kill "$httpd" 2>/dev/null || true
    wait "$httpd" 2>/dev/null || true
  fi
  for pf in "$TIDED_HOME"/daemon*.pid; do
    if [ -f "$pf" ]; then
      dpid="$(cat "$pf" 2>/dev/null || true)"
      if [ -n "$dpid" ]; then
        kill "$dpid" 2>/dev/null || true
      fi
    fi
  done
  rm -rf "$work"
}
trap cleanup EXIT INT TERM

CGO_ENABLED=0 go build -o "$work/tided" ./cmd/tided
T="$work/tided"
cp -R harness/tasks/site "$work/site"
port=$((21000 + $$ % 10000))
python3 -m http.server "$port" --bind 127.0.0.1 --directory "$work/site" >"$work/access.log" 2>&1 &
httpd=$!
sleep 1

# two projects, one shared source, plus a folder module in the second
mkdir -p "$work/a" "$work/b" "$work/b/notes"
printf 'alpha\n' > "$work/b/notes/a.md"
printf '[project]\nname = "m1a"\n[[module]]\nname = "docs"\nsource = "http://127.0.0.1:%s/index.html"\nschedule = "1h"\n' "$port" > "$work/a/tided.toml"
printf '[project]\nname = "m1b"\n[[module]]\nname = "docs"\nsource = "http://127.0.0.1:%s/index.html"\nschedule = "1h"\n[[module]]\nname = "notes"\nsource = "./notes"\nshape = "folder"\nschedule = "1s"\n[budget]\ntokens_per_day = 40\n' "$port" > "$work/b/tided.toml"
(cd "$work/a" && $T sync >/dev/null 2>&1)
(cd "$work/b" && $T sync >/dev/null 2>&1)
sleep 1
before=$(grep -c "GET /index.html" "$work/access.log" || true)
$T fetch -force >/dev/null 2>&1
sleep 1
after=$(grep -c "GET /index.html" "$work/access.log" || true)
[ "$((after - before))" -eq 1 ] || { echo "M1: a shared source was fetched $((after - before)) times in one pass, want 1"; exit 1; }

for p in a b; do
  (cd "$work/$p" && python3 - "$T" "m1$p" <<'EOF') || { echo "M1: project $p cannot read the shared docs over MCP"; exit 1; }
import json, subprocess, sys
p = subprocess.Popen([sys.argv[1], "mcp"], stdin=subprocess.PIPE, stdout=subprocess.PIPE, stderr=subprocess.DEVNULL, text=True)
def send(o): p.stdin.write(json.dumps(o) + "\n"); p.stdin.flush()
def recv(): return json.loads(p.stdout.readline())
send({"jsonrpc": "2.0", "id": 1, "method": "initialize", "params": {"protocolVersion": "2025-06-18", "capabilities": {}, "clientInfo": {"name": "m1gate", "version": "0"}}}); recv()
send({"jsonrpc": "2.0", "method": "notifications/initialized"})
send({"jsonrpc": "2.0", "id": 2, "method": "resources/read", "params": {"uri": "tided://%s/docs/index" % sys.argv[2]}})
contents = recv()["result"]["contents"]
env = json.loads(contents[0]["text"])
fenced = contents[1]["text"] if len(contents) > 1 else ""
p.stdin.close(); p.wait(timeout=5)
sys.exit(0 if env.get("framing") == "delimited" and "Home" in fenced and env["fresh_as_of"] else 1)
EOF
done

# folder change within the interval (the daemon that sync started ticks every second)
printf 'beta\n' > "$work/b/notes/b.md"
sleep 3
$T read notes -project m1b -path b.md -harness gate-folder | grep -q '"content": "beta' || { echo "M1: folder change not seen"; $T status -project m1b; exit 1; }

# budget: tokens_per_day 40 on project m1b; reads refuse after the counter passes it, the session stays up
(cd "$work/b" && python3 - "$T" <<'EOF') || { echo "M1: budget refusal did not behave"; exit 1; }
import json, subprocess, sys
p = subprocess.Popen([sys.argv[1], "mcp"], stdin=subprocess.PIPE, stdout=subprocess.PIPE, stderr=subprocess.DEVNULL, text=True)
def send(o): p.stdin.write(json.dumps(o) + "\n"); p.stdin.flush()
def recv(): return json.loads(p.stdout.readline())
send({"jsonrpc": "2.0", "id": 1, "method": "initialize", "params": {"protocolVersion": "2025-06-18", "capabilities": {}, "clientInfo": {"name": "hungry", "version": "0"}}}); recv()
send({"jsonrpc": "2.0", "method": "notifications/initialized"})
refused = None
for i in range(20):
    send({"jsonrpc": "2.0", "id": 10 + i, "method": "tools/call", "params": {"name": "tided_read", "arguments": {"module": "docs"}}})
    r = recv()
    if r["result"].get("isError"):
        sys.exit(1)
    env = json.loads(r["result"]["content"][0]["text"])
    if env.get("refused"):
        refused = env; break
if not refused or refused["content"] != "" or not refused["truncated"] or refused["refused"] != "tokens_per_day":
    sys.exit(1)
send({"jsonrpc": "2.0", "id": 99, "method": "tools/call", "params": {"name": "tided_list", "arguments": {}}})
ok = "result" in recv()
p.stdin.close(); p.wait(timeout=5)
sys.exit(0 if ok else 1)
EOF
$T read docs -project m1b -harness other | grep -q '"refused"' && { echo "M1: another harness was refused on the first harness's counter"; exit 1; }

# the recorded harness rows
grep -q "Linux, no GPU" harness/README.md || { echo "M1: harness/README.md has no Linux row"; exit 1; }
grep -q '^| `tided`' harness/usecases/README.md || { echo "M1: harness/usecases/README.md has no tided row yet (M1.3-a3)"; exit 1; }
grep -q 'through `tided mcp`' harness/README.md && grep -q '^| through `tided mcp`' harness/README.md || { echo "M1: harness/README.md has no row for tree.json through tided mcp yet (M1.3-a2)"; exit 1; }

echo "M1: met"
