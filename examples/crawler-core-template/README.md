# Crawler Core Template (`examples/crawler-core-template/`)

Ready-to-copy starter showing how to compose TIDED's open Crawler Core and data-freshness keeper
across **modules**, **observation modes / parsers**, **timers**, **opt-in tools (including the
built-in redirect follower)**, **pluggable external drivers**, **agent skills**, and **decoupled
formula policy gates**.

See [docs/user/extending.md](../../docs/user/extending.md) for the full extension guide.

## What is inside

| File | Purpose |
|---|---|
| [tided.toml](tided.toml) | Annotated manifest demonstrating HTTP freshness, `shape = "components"`, selectable `parsers`, `schedule`/`host_interval`/`render_wait` timers, `capture = "package"` and `"screenshot"`, `tools = ["redirect_trace", "screenshot"]`, and external `driver = "custom"` |
| [drivers/template-driver.sh](drivers/template-driver.sh) | Minimal runnable `fetch-worker` driver (`WorkerRequest` stdin JSON -> `WorkerResponse` stdout JSON) showing how to wrap external crawlers or lightweight headless browsers (Playwright, Selenium, Rust/Zig CDP engines such as OxiBrowser/Lightpanda, `curl`, `httpx`, or custom scripts) |
| [search/template-search.sh](search/template-search.sh) | Minimal runnable `tided.search/v1` BYOK seed-search adapter showing how to plug custom search APIs (Tavily, Exa, Kagi, internal directories) into `tided discover -query ... -search <slug>` |
| [skills/template-skill.md](skills/template-skill.md) | Portable agent skill template attaching Claude Code, Cursor, Codex, or local models over `tided mcp` and `tided features` |

## Quick local verification (offline driver template)

```sh
CGO_ENABLED=0 go build -o ./tided ./cmd/tided
work=$(mktemp -d)
cat > "$work/tided.toml" <<'EOF'
[project]
name = "driver-demo"

[[module]]
name = "custom-slot"
source = "https://custom.example.org/feed"
schedule = "1h"
shape = "components"
driver = "custom"
render_wait = "2000ms"
EOF

(cd "$work" && TIDED_HOME="$work/store" \
  TIDED_DRIVER_CUSTOM="$OLDPWD/examples/crawler-core-template/drivers/template-driver.sh" \
  "$OLDPWD/tided" sync -once)
(cd "$work" && TIDED_HOME="$work/store" "$OLDPWD/tided" read custom-slot)
(cd "$work" && TIDED_HOME="$work/store" "$OLDPWD/tided" features)
```

## Quick local verification (BYOK seed-search adapter)

```sh
TIDED_SEARCH_CUSTOM="$PWD/examples/crawler-core-template/search/template-search.sh" \
TIDED_SEARCH_CUSTOM_SEED_URLS="https://www.govinfo.gov/app/collection/USCODE,https://uscode.house.gov/download.html" \
  ./tided discover -query "us code title 26" -search custom -search-only
```

Or use the built-in BYOK providers directly (your key stays in the pre-discovery search step and
never enters `discover-worker`):

```sh
# Brave Search API
TIDED_SEARCH_BRAVE_API_KEY=... ./tided discover -query "us code title 26" -search brave -emit-toml

# Google Programmable Search (Custom Search JSON API)
TIDED_SEARCH_GOOGLE_API_KEY=... TIDED_SEARCH_GOOGLE_CX=... ./tided discover -query "us code title 26" -search google -emit-toml

# Self-hosted SearXNG (requires format=json enabled in search.formats)
TIDED_SEARCH_SEARXNG_URL=http://127.0.0.1:8888 ./tided discover -query "us code title 26" -search searxng -emit-toml
```

## Built-in basic redirect follower vs. external tools

`tools = ["redirect_trace"]` provides a clean-room, polite linear HTTP redirect follower
(RFC 9110 `3xx` hops up to `maxRedirects = 5`, `https`-to-`http` downgrade refusal, sorted
`set_cookie_names` with values stripped, plus static non-executing `<meta http-equiv="refresh">`
and inline JS redirect indicators).

When a workflow needs specialized network probing, browser automation, or multi-hop policy
analysis beyond TIDED's built-in polite fetcher, plug external open-source tools cleanly into the
`fetch-worker` or `tided features` boundaries:

- **Browser automation & lightweight headless engines:** [Playwright](https://playwright.dev/), [Selenium](https://www.selenium.dev/), and emerging lightweight Rust/Zig headless browsers (such as OxiBrowser, Obscura, Lightpanda, or Servo/Verso) wrapped behind `tided-driver-<slug>` (`docs/design/pluggable-drivers.md`).
- **HTTP & redirect inspection:** [curl](https://curl.se/) (`curl -IL`) or [ProjectDiscovery httpx](https://github.com/projectdiscovery/httpx) for custom header/redirect diagnostics feeding into a `fetch-worker` wrapper.
- **Deterministic 3-valued policy gating:** [Graphula](https://github.com/VeronAImars/graphula) via `tided features -graph ...` and `tided gate` (`examples/policy-gate/`).
