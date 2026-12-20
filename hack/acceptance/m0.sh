#!/bin/sh
# M0 gate (docs/PHASES.md M0.1-a1): add a local fixture site -> status shows fresh within one
# schedule tick -> change a page -> next tick status shows changed_since set -> MCP read returns the
# new content with fresh_as_of after the change. exit 0 = met.
set -eu
cd "$(dirname "$0")/../.."
work=$(mktemp -d)
export TIDED_HOME="$work/home"
export TIDED_ALLOW_LOOPBACK=1
export TIDED_TICK=1s
site="$work/site"
cp -R harness/tasks/site "$site"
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
port=$((20000 + $$ % 10000))
python3 -m http.server "$port" --bind 127.0.0.1 --directory "$site" >/dev/null 2>&1 &
httpd=$!
sleep 1

T="$work/tided"
$T add http://127.0.0.1:$port/about.html -name about -schedule 2s -project m0gate >/dev/null
$T status -project m0gate | grep -q "about .*fresh" || { echo "M0: not fresh after add"; exit 1; }

# the daemon that `add` started ticks every second here ($TIDED_TICK)
sleep 3
$T status -project m0gate | grep -q "about .*fresh" || { echo "M0: daemon tick did not keep it fresh"; exit 1; }
$T status -project m0gate | grep -q "about .*fresh .* 1 .* -" || { echo "M0: a same fetch must add no version"; exit 1; }

sed -i.bak 's/<h1>/<h1>M0GATE /' "$site/about.html"
sleep 4
$T status -project m0gate | grep -q "about .*fresh .* 2 .*20" || { echo "M0: changed page did not set changed_since on the next tick"; $T status -project m0gate; exit 1; }

python3 - "$T" <<'EOF' || { echo "M0: MCP read did not return the new content with fresh_as_of"; exit 1; }
import json, subprocess, sys
p = subprocess.Popen([sys.argv[1], "mcp", "-project", "m0gate"], stdin=subprocess.PIPE, stdout=subprocess.PIPE, stderr=subprocess.DEVNULL, text=True)
def send(o): p.stdin.write(json.dumps(o) + "\n"); p.stdin.flush()
def recv(): return json.loads(p.stdout.readline())
send({"jsonrpc": "2.0", "id": 1, "method": "initialize", "params": {"protocolVersion": "2025-06-18", "capabilities": {}, "clientInfo": {"name": "m0gate", "version": "0"}}}); recv()
send({"jsonrpc": "2.0", "method": "notifications/initialized"})
send({"jsonrpc": "2.0", "id": 2, "method": "resources/read", "params": {"uri": "tided://m0gate/about/index"}})
contents = recv()["result"]["contents"]
env = json.loads(contents[0]["text"])
fenced = contents[1]["text"] if len(contents) > 1 else ""
p.stdin.close(); p.wait(timeout=5)
ok = env.get("framing") == "delimited" and env.get("delimiter_id") and "M0GATE" in fenced and env["fresh_as_of"] and env["changed_since"] and not env["stale"]
print("envelope:", {k: env[k] for k in ("fresh_as_of", "changed_since", "stale", "bytes", "tokens_estimate", "truncated", "framing")})
sys.exit(0 if ok else 1)
EOF

echo "M0: met"
