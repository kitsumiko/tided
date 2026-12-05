# Roadmap

Grouped by minor version. What a version contains is the promise; when it ships is not. Delivery
state lives in `docs/PHASES.md` (the phase ledger) and is proven by `hack/acceptance/phases.json`;
this file never claims more than the ledger does. The design behind each phase is `docs/DESIGN.md`;
the numbered requirements are `docs/REQUIREMENTS.md`.

TIDED keeps your agent's grounding current: a daemon on your machine fetches the sources you
declare on a schedule, keeps what changed, and serves bounded reads with freshness attached over
MCP. The keeper engine and its pluggable `fetch-worker` driver contract are open source
([DR-003](docs/decisions/DR-003-open-source-scope-and-contracts.md)); external UI clients,
agent orchestrators, and custom fetch drivers live in separate repositories and speak the same
open contracts.

## v0.1 — the open keeper, CLI only

One static Go binary (`CGO_ENABLED=0`). `tided add <url>` or `tided sync` declares modules; the
daemon keeps them current; `tided status` shows fresh or stale; `tided mcp` serves bounded reads to
Claude Code, Cursor, Codex, or a local model.

- **M0 walking skeleton:** add, fetch on schedule, store versions, status, one MCP read
- **M1 modules and the manifest:** `tided.toml` per project, project from cwd, folder and feed
  shapes, read/daily budget ceilings, and the reference harness (`harness/`)
- **M2 fetch isolation, politeness, modular crawler core, and policy export:** isolated
  `tided fetch-worker` subprocess, `robots.txt`, per-host interval/concurrency limits, HTML5
  boilerplate-stripped change detection, `shape = "pages"` link-walking, optional fail-closed
  headless render tier, M2.3 bounded local reference upkeep, M2.4 bounded news modules, M2.5
  structural HTML5 extraction (`shape = "components"`, `parsers`, offline `tided parse`), M2.6
  modular crawler core modes (`driver`, `render_wait`, `capture = "package" | "screenshot"`, opt-in
  `tools = ["redirect_trace", "screenshot"]`), and M2.7 decoupled formula-gate feature export
  (`tided features`, optional `tided gate` subprocess bridge;
  [DR-006](docs/decisions/DR-006-structural-capture-and-policy-export.md))
- **M3 install and packaging:** Homebrew tap cask (`tided-io/tided`), signed and notarized CLI,
  `install.sh`, per-user launchd agent, and fresh-VM verification

## v0.2 — open driver ecosystem, registry spec, and public launch

- **External drivers and policy packs:** community `fetch-worker` adapters (Playwright / Selenium
  speaking `docs/design/pluggable-drivers.md`) and external `graphula/v1` policy packs consuming
  `tided features` ([DR-006](docs/decisions/DR-006-structural-capture-and-policy-export.md))
- **M5 module registry:** publish a module, add one by name, public module index specification
- **M6 public launch:** Apache-2.0 licence and `NOTICE`, `CHANGELOG.md`, release engineering, docs
  site (`tided.io`), and the v0.2 graduation bar

## External clients and custom drivers (outside this repository)

External desktop UIs, agent orchestrators, and custom fetch drivers live in separate repositories
and attach strictly over TIDED's open `tided.toml`, `fetch-worker`, CLI JSON, and MCP contracts
([DR-003](docs/decisions/DR-003-open-source-scope-and-contracts.md)).

## Not yet assigned to a minor version

- Windows and Linux service managers (`systemd`, Windows service)
- Interop with filesystem-shaped context tools (mount TIDED content as paths)
- A browser extension that adds the page you are on as a module

## Non-goals

- A web search index. Discovery is a module's upstream under the user's own key.
- Per-page or per-query billing on the open engine, ever.
- An answer engine or a chat. TIDED returns content with freshness; the agent does the thinking.
- Ranking black boxes. Reads are exact and bounded.
