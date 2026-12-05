# DR-003 — Open-source scope, Apache-2.0 licence, and wire-contract boundary

**Date:** 2026-12-01 (scoped to open-source repository 2026-12-03). **Status:** decided. **Maintainer:** veronaimars.

## Question

What does the open-source `tided-io/tided` repository ship, under what licence, and what wire
contracts keep the keeper self-sufficient and cleanly extensible?

## Context

- TIDED is designed as a trustworthy local substrate for coding agents, verification pipelines,
  external orchestrators, and local tools: a single static binary you run on your own machine to
  keep declared sources current and serve exact, bounded reads over CLI and MCP.
- The open substrate must be complete on its own, with zero capability gates, zero accounts, and
  zero friction for open-source projects and external agent harnesses to depend on it directly.
- Standard local acquisition (polite HTTP, RSS/Atom, JSON, link indexes, local folder syncing,
  bounded local upkeep, and standard browser adapters built on Chrome, Playwright, or Selenium)
  belongs in the open core behind a clean, modular `fetch-worker` driver protocol.

## Decision

### 1. Licence and visibility

- `tided-io/tided` is private during pre-launch preparation (no `LICENSE` file committed until M6
  public launch) and ships under **Apache-2.0 with DCO (`Signed-off-by:`)** when made public.

### 2. Complete open-source substrate (`tided-io/tided`)

Everything one developer, open-source project, external agent orchestrator, or local client needs
to keep sources current and serve bounded grounding locally, forever, with no account:

- **Keeper engine:** CLI, local daemon, `tided.toml` project manifest, content-addressed versioned
  store (`fresh_as_of`, `changed_since`, `sha256`, `source`, `content_type`), per-harness read and
  grep budgets (R-14, R-15), bounded local reference upkeep (`tided upkeep`), bounded news modules,
  and the MCP stdio server (`resources/list`, `resources/read`, `tided_list`, `tided_read`,
  `tided_grep`).
- **Clean open crawler core & modular `fetch-worker` driver contract:** isolated subprocess
  protocol (`WorkerRequest` stdin JSON → `WorkerResponse` stdout JSON, stripped environment,
  bounded pipes) with configurable timing, `robots.txt`, `host_interval`, `max_concurrent`,
  `include`/`exclude` filters, and HTML5 boilerplate stripping (`docs/design/pluggable-drivers.md`).
- **Standard open drivers:** built-in polite HTTP (`page`, `pages`, `raw`, `links`, `feed`, `json`,
  `news`), local `folder` sync, basic local Chrome/Chromium `--dump-dom`, and open protocol specs
  for external Playwright/Selenium drivers.
- **Open schemas and reference examples:** `tided.toml`, the JSON read envelope, `tided status -json`,
  statutory-source monitoring (`examples/us-federal-tax/`), and the local-model reference harness
  (`harness/`).

### 3. Open guarantees and contract boundary

1. **No capability gates on the local keeper.** Every feature compiled into `tided-io/tided` runs
   locally with zero accounts, keys, or unlock flags.
2. **No per-page or per-query metering.** Budgets (`bytes_per_fetch`, `bytes_per_read`,
   `tokens_per_read`, `tokens_per_day`) enforce user-configured local safety limits, never billing.
3. **Zero proprietary code in this repository.** External UI clients, orchestrators, and custom
   fetch drivers live in separate repositories and attach strictly over the same documented
   `tided.toml`, `fetch-worker`, CLI JSON, and MCP wire contracts.
4. **Clean-room separation ([DR-001](DR-001-independent-and-clean-room.md)).** Every artifact in
   `tided-io/tided` is written from public sources with a URL per claim or from TIDED's own fetches.

## Consequences

- `tided-io/tided` stays tightly scoped to the open keeper (`M0`–`M3`), open driver ecosystem and
  module registry specification (`M5`), and public Apache-2.0 launch (`M6`).
- Downstream open-source ecosystems (coding agents, statutory/regulatory verification pipelines,
  external orchestrators, and local-model harnesses) can depend on `tided` as a complete,
  self-sufficient local substrate.
- External clients and custom fetch drivers remain decoupled outside this repository and never
  clutter `tided-io/tided`'s decision records or phase ledger.
