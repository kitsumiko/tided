"""Exercise the built keeper over CLI, stdio MCP and a scheduled restart."""
import http.server
import json
import os
from pathlib import Path
import select
import subprocess
import sys
import tempfile
import threading
import time

binary = str(Path(sys.argv[1]).resolve())
article = "Baseline"
mode = "ok"
hits = 0


class Handler(http.server.BaseHTTPRequestHandler):
    def log_message(self, *args):
        pass

    def do_GET(self):
        global hits
        hits += 1
        if self.path == "/robots.txt":
            self.send_response(404)
            self.end_headers()
            return
        if self.path == "/feed":
            body = '<rss><channel><item><guid>fixture-1</guid><link>/article</link></item></channel></rss>'
            mime = "application/rss+xml"
        elif mode == "rate":
            self.send_response(429)
            self.send_header("Retry-After", "120")
            self.end_headers()
            return
        else:
            body = "<html><body><article><h1>Fixture article</h1><p>" + article + " Evidence from a synthetic publisher." * 10 + "</p></article></body></html>"
            mime = "text/html"
        self.send_response(200)
        self.send_header("Content-Type", mime)
        self.end_headers()
        self.wfile.write(body.encode())


with tempfile.TemporaryDirectory() as tmp:
    root = Path(tmp)
    env = dict(os.environ, TIDED_HOME=str(root / "home"))
    server = http.server.ThreadingHTTPServer(("127.0.0.1", 0), Handler)
    thread = threading.Thread(target=server.serve_forever, daemon=True)
    thread.start()
    (root / "tided.toml").write_text(f'''
[project]
name = "news-gate"
[[module]]
name = "advisories"
source = "http://127.0.0.1:{server.server_port}/feed"
shape = "news"
schedule = "1h"
[module.news]
max_items = 1
max_retained_items = 2
max_revisions = 2
min_interval = "1ms"
''')
    processes = []

    def run(*args, ok=True):
        result = subprocess.run([binary, *args], cwd=root, env=env, text=True, capture_output=True, timeout=15)
        assert (result.returncode == 0) == ok, (args, result.stdout, result.stderr)
        return result.stdout

    def read(path=None, limit=None):
        args = ["read", "advisories"]
        if path:
            args += ["-path", path]
        if limit:
            args += ["-max-bytes", str(limit)]
        return json.loads(run(*args))

    def snapshot():
        return json.loads(read()["content"])

    def start_mcp():
        p = subprocess.Popen([binary, "mcp"], cwd=root, env=env, stdin=subprocess.PIPE, stdout=subprocess.PIPE, stderr=subprocess.PIPE, text=True)
        processes.append(p)
        rpc(p, "initialize", {"protocolVersion": "2025-06-18", "capabilities": {}, "clientInfo": {"name": "news-gate", "version": "1"}})
        p.stdin.write(json.dumps({"jsonrpc": "2.0", "method": "notifications/initialized"}) + "\n")
        p.stdin.flush()
        return p

    def rpc(p, method, params):
        p.stdin.write(json.dumps({"jsonrpc": "2.0", "id": 1, "method": method, "params": params}) + "\n")
        p.stdin.flush()
        assert select.select([p.stdout], [], [], 10)[0], "MCP timed out"
        result = json.loads(p.stdout.readline())
        assert "error" not in result, result
        return result["result"]

    try:
        run("sync", "-once")
        assert not list((root / "home").glob("daemon*.pid")), "one-shot started a daemon"
        first = snapshot()
        assert first["sequence"] == 1 and first["items"][0]["selected_this_refresh"]
        original_path = first["items"][0]["revisions"][0]
        revision = json.loads(read(original_path)["content"])
        assert "Baseline" in revision["text"] and "published" not in revision
        assert "<article>" in read(revision["article_capture"])["content"]
        run("fetch", "-project", "news-gate", "-force")
        assert snapshot() == first, "unchanged input changed revisions"
        article = "Correction"
        run("fetch", "-project", "news-gate", "-force")
        second = snapshot()
        assert second["sequence"] == 2
        path = second["items"][0]["revisions"][0]
        assert json.loads(read(path)["content"])["previous_revision"] == original_path
        assert "Baseline" in json.loads(read(original_path)["content"])["text"]
        bounded = read(path, 50)
        assert bounded["truncated"] and len(bounded["content"].encode()) == 50
        def unwrap(blocks):
            meta = json.loads(blocks[0]["text"])
            assert meta.get("framing") == "delimited" and meta.get("delimiter_id"), meta
            nonce = meta["delimiter_id"]
            fenced = blocks[1]["text"]
            open_tag = f'<tided-data id="{nonce}">\n'
            close_tag = f'\n</tided-data id="{nonce}">'
            i = fenced.index(open_tag) + len(open_tag)
            j = fenced.rindex(close_tag)
            return meta, fenced[i:j]

        p = start_mcp()
        result = rpc(p, "tools/call", {"name": "tided_read", "arguments": {"module": "advisories"}})
        _, body = unwrap(result["content"])
        assert json.loads(body) == second
        result = rpc(p, "tools/call", {"name": "tided_read", "arguments": {"module": "advisories", "path": path, "max_bytes": 50}})
        _, body_bounded = unwrap(result["content"])
        assert body_bounded == bounded["content"]
        uri = "tided://news-gate/advisories/" + path
        result = rpc(p, "resources/read", {"uri": uri})
        _, res_body = unwrap(result["contents"])
        assert "Correction" in json.loads(res_body)["text"]
        before = read()
        mode = "rate"
        run("fetch", "-project", "news-gate", "-force", ok=False)
        failed = read()
        assert failed["fresh_as_of"] == before["fresh_as_of"] and failed["content"] == before["content"]
        assert failed["stale"] and failed["errors"] and failed["next_attempt"]
        count = hits
        run("fetch", "-project", "news-gate", "-force", ok=False)
        assert hits == count, "forced retry bypassed persisted backoff"
        run("sync", "-once", ok=False)
        assert hits == count, "sync bypassed persisted backoff"
        result = rpc(p, "tools/call", {"name": "tided_read", "arguments": {"module": "advisories"}})
        assert json.loads(result["content"][0]["text"])["errors"]
        p.stdin.close()
        p.wait(timeout=5)
        # Reset only the fixture's retry time to exercise recovery without waiting two minutes.
        state_path = root / "home/modules/news-gate/advisories/state.json"
        state = json.loads(state_path.read_text())
        state.pop("next_attempt")
        state_path.write_text(json.dumps(state))
        mode = "ok"
        article = "Scheduled correction"
        manifest = root / "tided.toml"
        manifest.write_text(manifest.read_text().replace('schedule = "1h"', 'schedule = "200ms"'))
        run("sync", "-once")
        assert not read().get("errors")
        article = "Daemon correction"
        daemon = subprocess.Popen([binary, "daemon", "-project", "news-gate", "-tick", "50ms"], cwd=root, env=env, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
        processes.append(daemon)
        deadline = time.monotonic() + 5
        while snapshot()["sequence"] < 4 and time.monotonic() < deadline:
            time.sleep(0.1)
        last = snapshot()
        assert last["sequence"] == 4 and last["pruned_through"] == 2
        daemon.terminate()
        daemon.wait(timeout=5)
        assert "Daemon correction" in json.loads(read(last["items"][0]["revisions"][0])["content"])["text"]
        versions = root / "home/modules/news-gate/advisories/versions"
        assert len([p for p in versions.iterdir() if p.is_dir() and not p.name.startswith(".")]) == 2
        print("news: CLI, MCP, evidence, correction, retention, failed refresh, retry and scheduling verified")
    finally:
        for p in processes:
            if p.poll() is None:
                p.terminate()
                p.wait(timeout=5)
        server.shutdown()
        server.server_close()
