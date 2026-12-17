#!/bin/sh
# Minimal runnable external seed-search adapter (`tided.search/v1`).
#
# Wire contract (docs/design/discovery.md §3.4):
#   stdin:  {"schema":"tided.search/v1","provider":"<slug>","query":"...","limit":5,"timeout_ms":20000}
#   stdout: {"schema":"tided.search/v1","provider":"<slug>","query":"...","results":[{"url":"https://...","title":"..."}]}
#
# Usage:
#   TIDED_SEARCH_CUSTOM="$PWD/examples/crawler-core-template/search/template-search.sh" \
#   TIDED_SEARCH_CUSTOM_SEED_URLS="https://www.govinfo.gov/app/collection/USCODE,https://uscode.house.gov/download.html" \
#   ./tided discover -query "us code title 26" -search custom -search-only
#
# TIDED runs this adapter inside an empty temp directory with $TIDED_HOME, $HOME, and other
# providers' credentials withheld. Only variables prefixed with TIDED_SEARCH_<UPPER_SLUG>_*
# are forwarded (for example TIDED_SEARCH_TAVILY_API_KEY when registered as -search tavily).
set -eu

exec python3 -c '
import json, os, sys

req = json.load(sys.stdin)
provider = req.get("provider", "custom")
query = req.get("query", "")
limit = int(req.get("limit", 5) or 5)

# Replace this block with your own JSON search API call (e.g., Tavily, Exa, Kagi, or an
# internal company directory). Never emit third-party snippets; return seed URLs + titles only.
slug = provider.upper().replace("-", "_")
env_key = f"TIDED_SEARCH_{slug}_SEED_URLS"
raw_urls = os.environ.get(env_key, "")
results = []
for raw in raw_urls.split(","):
    u = raw.strip()
    if u:
        results.append({"url": u, "title": f"Seed for {query}"})

json.dump({
    "schema": "tided.search/v1",
    "provider": provider,
    "query": query,
    "results": results[:limit],
}, sys.stdout)
sys.stdout.write("\n")
'
