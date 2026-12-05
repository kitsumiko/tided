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
| [drivers/template-driver.sh](drivers/template-driver.sh) | Minimal runnable `fetch-worker` driver (`WorkerRequest` stdin JSON -> `WorkerResponse` stdout JSON) showing how to wrap external crawlers (Playwright, Selenium, `curl`, `httpx`, or custom scripts) |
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

## Built-in basic redirect follower vs. external tools

`tools = ["redirect_trace"]` provides a clean-room, polite linear HTTP redirect follower
(RFC 9110 `3xx` hops up to `maxRedirects = 5`, `https`-to-`http` downgrade refusal, sorted
`set_cookie_names` with values stripped, plus static non-executing `<meta http-equiv="refresh">`
and inline JS redirect indicators).

When a workflow needs specialized network probing, browser automation, or multi-hop policy
analysis beyond TIDED's built-in polite fetcher, plug external open-source tools cleanly into the
`fetch-worker` or `tided features` boundaries:

- **Browser automation:** [Playwright](https://playwright.dev/) or [Selenium](https://www.selenium.dev/) wrapped behind `tided-driver-<slug>` (`docs/design/pluggable-drivers.md`).
- **HTTP & redirect inspection:** [curl](https://curl.se/) (`curl -IL`) or [ProjectDiscovery httpx](https://github.com/projectdiscovery/httpx) for custom header/redirect diagnostics feeding into a `fetch-worker` wrapper.
- **Deterministic 3-valued policy gating:** [Graphula](https://github.com/VeronAImars/graphula) via `tided features -graph ...` and `tided gate` (`examples/policy-gate/`).
