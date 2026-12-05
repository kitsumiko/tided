#!/bin/sh
# Minimal external `fetch-worker` driver template for TIDED (`driver = "custom"`).
# Wire contract: docs/design/pluggable-drivers.md
#
# Run locally with:
#   TIDED_DRIVER_CUSTOM=./drivers/template-driver.sh tided sync -once
#
# Swap the body below to wrap Playwright (https://playwright.dev/), Selenium
# (https://www.selenium.dev/), curl (https://curl.se/), ProjectDiscovery httpx
# (https://github.com/projectdiscovery/httpx), or any custom crawler while keeping
# TIDED's stripped-env temp-workdir isolation and content-addressed freshness store.
set -eu

if [ -n "${TIDED_HOME:-}" ]; then
  echo "sandbox violation: TIDED_HOME must not be visible inside fetch-worker" >&2
  exit 9
fi

exec python3 -c '
import base64, json, sys

req = json.loads(sys.stdin.read())
source = req.get("source", "")
wait_ms = req.get("render_wait_ms", 0)
capture = req.get("capture", "snapshot")
tools = req.get("tools", [])

# Replace this synthetic payload with your external fetcher (Playwright, Selenium, httpx, curl, etc.).
# Keep wall-clock timestamps out of stored bytes so unchanged upstream content hashes identically.
body = json.dumps({
    "driver_template": "custom",
    "source": source,
    "render_wait_ms": wait_ms,
    "capture": capture,
    "tools": tools,
}, indent=2, sort_keys=True).encode("utf-8") + b"\n"

resp = {
    "files": [
        {
            "path": "index",
            "content": base64.b64encode(body).decode("ascii"),
            "mime_type": "application/json",
        }
    ],
    "final_url": source,
    "content_type": "application/json",
    "raw_bytes": len(body),
}
print(json.dumps(resp))
'
