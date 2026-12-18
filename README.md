<!-- markframe:start -->
<p align="center">
  <picture><source media="(prefers-color-scheme: dark)" srcset="./brand/readme/hero.svg"/><source media="(prefers-color-scheme: light)" srcset="./brand/readme/hero-light.svg"/><img src="./brand/readme/hero.svg" width="100%" alt="TIDED — Discover. Self-heal. Keep sources current."/></picture>
</p>

<p align="center">
  <a href="#build-and-quick-start"><picture><source media="(prefers-color-scheme: dark)" srcset="./brand/readme/nav-quick-start.svg"/><source media="(prefers-color-scheme: light)" srcset="./brand/readme/nav-quick-start-light.svg"/><img src="./brand/readme/nav-quick-start.svg" alt="Quick Start"/></picture></a>&nbsp;
  <a href="./docs/design/discovery.md"><picture><source media="(prefers-color-scheme: dark)" srcset="./brand/readme/nav-discovery.svg"/><source media="(prefers-color-scheme: light)" srcset="./brand/readme/nav-discovery-light.svg"/><img src="./brand/readme/nav-discovery.svg" alt="Discovery"/></picture></a>&nbsp;
  <a href="./docs/user/local-models-and-agents.md"><picture><source media="(prefers-color-scheme: dark)" srcset="./brand/readme/nav-agents-skills.svg"/><source media="(prefers-color-scheme: light)" srcset="./brand/readme/nav-agents-skills-light.svg"/><img src="./brand/readme/nav-agents-skills.svg" alt="Agents &amp; Skills"/></picture></a>&nbsp;
  <a href="./docs/user/extending.md"><picture><source media="(prefers-color-scheme: dark)" srcset="./brand/readme/nav-extending.svg"/><source media="(prefers-color-scheme: light)" srcset="./brand/readme/nav-extending-light.svg"/><img src="./brand/readme/nav-extending.svg" alt="Extending"/></picture></a>&nbsp;
  <a href="https://tided.io"><picture><source media="(prefers-color-scheme: dark)" srcset="./brand/readme/nav-tided-io.svg"/><source media="(prefers-color-scheme: light)" srcset="./brand/readme/nav-tided-io-light.svg"/><img src="./brand/readme/nav-tided-io.svg" alt="tided.io"/></picture></a>
</p>

<p align="center">
  <a href="./docs/design/discovery.md">
    <picture><source media="(prefers-color-scheme: dark)" srcset="./brand/readme/feature.svg"/><source media="(prefers-color-scheme: light)" srcset="./brand/readme/feature-light.svg"/><img src="./brand/readme/feature.svg" width="100%" alt="Discover first. Self-heal moves. Keep current."/></picture>
  </a>
</p>

<p align="center">
  <a href="./docs/user/local-models-and-agents.md"><picture><source media="(prefers-color-scheme: dark)" srcset="./brand/readme/card-quickstart.svg"/><source media="(prefers-color-scheme: light)" srcset="./brand/readme/card-quickstart-light.svg"/><img src="./brand/readme/card-quickstart.svg" width="48.8%" alt="Agents, Skills &amp; Local HF"/></picture></a>&nbsp;
  <a href="./examples/crawler-core-template/README.md"><picture><source media="(prefers-color-scheme: dark)" srcset="./brand/readme/card-template.svg"/><source media="(prefers-color-scheme: light)" srcset="./brand/readme/card-template-light.svg"/><img src="./brand/readme/card-template.svg" width="48.8%" alt="Discovery &amp; Core Template"/></picture></a>
  <br/>
  <a href="./docs/user/grounded-small-models.md"><picture><source media="(prefers-color-scheme: dark)" srcset="./brand/readme/card-grounding.svg"/><source media="(prefers-color-scheme: light)" srcset="./brand/readme/card-grounding-light.svg"/><img src="./brand/readme/card-grounding.svg" width="48.8%" alt="Grounding Small Models"/></picture></a>&nbsp;
  <a href="./docs/PHASES.md"><picture><source media="(prefers-color-scheme: dark)" srcset="./brand/readme/card-phases.svg"/><source media="(prefers-color-scheme: light)" srcset="./brand/readme/card-phases-light.svg"/><img src="./brand/readme/card-phases.svg" width="48.8%" alt="Phases &amp; Local Gate"/></picture></a>
</p>

---
<!-- markframe:end -->

Working title: **TIDED**. Maintainer: veronaimars. Home: <https://tided.io>. Licensed under
[Apache-2.0](LICENSE) ([DR-003](docs/decisions/DR-003-open-source-scope-and-contracts.md)).

<!-- markframe:block:sec-what:start -->
<a id="what-it-does"></a>
<p align="center">
  <picture><source media="(prefers-color-scheme: dark)" srcset="./brand/readme/section-sec-what.svg"/><source media="(prefers-color-scheme: light)" srcset="./brand/readme/section-sec-what-light.svg"/><img src="./brand/readme/section-sec-what.svg" width="100%" alt="01 -- What It Does"/></picture>
</p>
<!-- markframe:block:sec-what:end -->

<!-- markframe:block:arch-layers:start -->
<p align="center">
  <picture><source media="(prefers-color-scheme: dark)" srcset="./brand/readme/diagram-arch-layers.svg"/><source media="(prefers-color-scheme: light)" srcset="./brand/readme/diagram-arch-layers-light.svg"/><img src="./brand/readme/diagram-arch-layers.svg" width="100%" alt="TIDED · OPEN-CORE ARCHITECTURE -- DISCOVER / ISOLATED KEEPER / READ &amp; POLICY"/></picture>
</p>
<!-- markframe:block:arch-layers:end -->

**Discover** authoritative feeds, sitemaps, and artifacts behind messy portals (or start from a
topic via BYOK search), **self-heal** broken `404` or relocated URLs with SHA-256 proof, and
**keep** declared sources current in a `tided.toml` checked into your repo. A single static Go
daemon fetches only what changed (`ETag`/`304` + boilerplate-stripped SHA-256 dedup) inside an
isolated subprocess worker and serves exact, bounded reads over CLI and MCP with `sha256`,
`source`, `content_type`, `fresh_as_of`, and `changed_since` attached.

<!-- markframe:block:open-boundary:start -->
<p align="center">
  <a href="./docs/decisions/DR-003-open-source-scope-and-contracts.md">
    <picture><source media="(prefers-color-scheme: dark)" srcset="./brand/readme/callout-open-boundary.svg"/><source media="(prefers-color-scheme: light)" srcset="./brand/readme/callout-open-boundary-light.svg"/><img src="./brand/readme/callout-open-boundary.svg" width="100%" alt="NOTE: Complete local open-source substrate — zero capability gates (DR-003)"/></picture>
  </a>
</p>
<!-- markframe:block:open-boundary:end -->

- **Bounded source discovery & self-healing (`tided discover`, `M2.8` / `R-47`–`R-51`):**
  start from a topic via BYOK ephemeral seed search (`-query` + `-search brave|google|searxng|<slug>`,
  zero stored third-party snippets, SSRF-filtered, keys withheld from `discover-worker`), run atomic
  single-URL `-mode probe` (classifying `robots.txt` outcomes separately from WAF HTML challenges),
  crack thin JS portals to verified RSS/Atom/sitemap surfaces (`-mode surface`), recover `404`/moved
  sources (`-mode relocate`), or perform bounded multi-hop cataloging (`-mode dig`) with reviewable
  `-emit-toml` proposals ([docs/design/discovery.md](docs/design/discovery.md)).
- **Composable escalation & Graphula formula gates (`tided features`, `tided gate -input -`):**
  export deterministic JSONL feature rows with exact string integers and honest JSON `null`
  missingness, and pipe atomic discovery probes or stored modules directly into an operator-installed
  `graphula` binary (`examples/policy-gate/discovery-escalation.graphula.json`) so deterministic
  3-valued rules — or your own agent — choose the escalation path outside model weights
  ([docs/design/formula-policy-gates.md](docs/design/formula-policy-gates.md),
  [examples/policy-gate/](examples/policy-gate/), [DR-006](docs/decisions/DR-006-structural-capture-and-policy-export.md)).
- **Portable across Claude Code, Codex, Antigravity & local Hugging Face models:** drop in the open
  Agent Skill at [skills/tided-discover/SKILL.md](skills/tided-discover/SKILL.md) and connect any
  agent or local model (`ollama`, `llama-server`, `vllm`) over read-only `tided mcp`
  ([docs/user/local-models-and-agents.md](docs/user/local-models-and-agents.md)).
- **Open keeper substrate & pluggable drivers:** complete locally for one developer or open-source
  project forever with zero capability gates and zero per-page metering
  ([DR-003](docs/decisions/DR-003-open-source-scope-and-contracts.md)). Standard HTTP shapes
  (`page`, `pages`, `raw`, `links`, `feed`, `json`, `components`), `render_wait`, `capture` modes,
  opt-in `tools` (`redirect_trace`, `screenshot`), and external drivers (`driver = "<slug>"`,
  supporting Chrome, Playwright, Selenium, or lightweight Rust/Zig CDP headless browsers) run inside
  stripped-env JSON subprocesses ([docs/design/pluggable-drivers.md](docs/design/pluggable-drivers.md),
  [docs/design/crawler-core-modes.md](docs/design/crawler-core-modes.md),
  [docs/design/page-components.md](docs/design/page-components.md)).
- **Statutory monitoring, bounded news, reference upkeep & grounding proof:** clean-room federal
  tax discovery ([examples/us-federal-tax/tided.toml](examples/us-federal-tax/tided.toml)), news
  ([docs/design/news-reference-module.md](docs/design/news-reference-module.md)), upkeep
  ([docs/design/reference-upkeep.md](docs/design/reference-upkeep.md)), and the reproducible
  small-model grounding method ([docs/user/grounded-small-models.md](docs/user/grounded-small-models.md),
  [harness/README.md](harness/README.md)).

<!-- markframe:block:sec-quickstart:start -->
<a id="build-and-quick-start"></a>
<p align="center">
  <picture><source media="(prefers-color-scheme: dark)" srcset="./brand/readme/section-sec-quickstart.svg"/><source media="(prefers-color-scheme: light)" srcset="./brand/readme/section-sec-quickstart-light.svg"/><img src="./brand/readme/section-sec-quickstart.svg" width="100%" alt="02 -- Build and Quick Start"/></picture>
</p>
<!-- markframe:block:sec-quickstart:end -->

Requires Go 1.27+ (`CGO_ENABLED=0` static build; store defaults to `$TIDED_HOME`, or
`$HOME/Library/Application Support/tided` on macOS and `$XDG_DATA_HOME/tided` on Linux):

```sh
CGO_ENABLED=0 go build -o ./tided ./cmd/tided
```

Discover authoritative sources, self-heal a `404` URL, or start from a topic (BYOK Brave, Google
CSE, self-hosted SearXNG, or custom `tided-search-<slug>`):

```sh
# Crack a thin JS portal into its official RSS feed & emit a reviewable tided.toml
./tided discover -mode surface -emit-toml https://www.govinfo.gov/app/collection/USCODE

# Recover where a 404 URL moved (zero files mutated)
./tided discover -mode relocate https://uscode.house.gov/download/download.shtml

# Bounded multi-hop dig into linked subpages, PDFs & ZIPs without downloading binaries
./tided discover -mode dig -max-depth 2 -max-pages 6 https://uscode.house.gov/download.html

# Start from a topic instead of a URL (BYOK) or pipe an atomic probe into Graphula
TIDED_SEARCH_BRAVE_API_KEY=... ./tided discover -query "us code title 26" -search brave -emit-toml
./tided discover -mode probe -features https://www.govinfo.gov/app/collection/USCODE \
  | ./tided gate -input - -graph examples/policy-gate/discovery-escalation.graphula.json -output action
```

Offline copy-paste check against this checkout (no internet, no background daemon started):

```sh
work=$(mktemp -d)
cp -R docs/decisions "$work/notes"
cat > "$work/tided.toml" <<'EOF'
[project]
name = "demo"

[[module]]
name = "decisions"
source = "./notes"
shape = "folder"
schedule = "10s"
EOF
(cd "$work" && TIDED_HOME="$work/store" "$OLDPWD/tided" sync -once)
(cd "$work" && TIDED_HOME="$work/store" "$OLDPWD/tided" status)
(cd "$work" && TIDED_HOME="$work/store" "$OLDPWD/tided" read decisions -max-bytes 200)
```

Real output from the build (verified 2026-11-30):

```text
PROJECT  MODULE     SHAPE   SCHEDULE  LAST FETCH            STATE  VERSIONS  CHANGED SINCE
demo     decisions  folder  10s       2026-12-01 05:56:45Z  fresh  1         -
```

```json
{
 "last_attempt": "2026-12-01T05:56:45Z",
 "uri": "tided://demo/decisions/index",
 "source": ".../notes",
 "sha256": "9edaa2c9b055b01cdb35f5a4474608da3c56e112ca8878fa261a20e319cbd515",
 "content_type": "text/plain",
 "fresh_as_of": "2026-12-01T05:56:45Z",
 "stale": false,
 "bytes": 13653,
 "tokens_estimate": 3414,
 "truncated": true,
 "content": "## DR-001-independent-and-clean-room.md\n# DR-001 — Independent and clean-room\n..."
}
```

Attach an MCP client from inside a project directory with `tided mcp`. See
[docs/user/quickstart.md](docs/user/quickstart.md) for HTTP, `pages`, `links`, `news`, and MCP
examples.

<!-- markframe:block:sec-memory:start -->
<a id="why-bounded-reads-beat-model-memory"></a>
<p align="center">
  <picture><source media="(prefers-color-scheme: dark)" srcset="./brand/readme/section-sec-memory.svg"/><source media="(prefers-color-scheme: light)" srcset="./brand/readme/section-sec-memory-light.svg"/><img src="./brand/readme/section-sec-memory.svg" width="100%" alt="03 -- Why Bounded Reads Beat Model Memory"/></picture>
</p>
<!-- markframe:block:sec-memory:end -->

In [harness/usecases/README.md](harness/usecases/README.md), the same local model (`Qwen3-30B-A3B`
Q4_K_M on CPU-only Linux, reasoning off) answered eight live external facts across three runs each
with truth read from the live source at run start:

<!-- markframe:block:memory-proof:start -->
<p align="center">
  <picture><source media="(prefers-color-scheme: dark)" srcset="./brand/readme/table-memory-proof.svg"/><source media="(prefers-color-scheme: light)" srcset="./brand/readme/table-memory-proof-light.svg"/><img src="./brand/readme/table-memory-proof.svg" width="100%" alt="TABLE 1 — LIVE EXTERNAL FACTS (QWEN3-30B-A3B CPU, 24 ROWS/ARM) · BOUNDED READS BEAT STALE MEMORY"/></picture>
</p>

<details>
<summary>Copy as Markdown</summary>

| Arm | What the model had | Correct | Stale Trust | Tokens / Task |
| :--- | :--- | ---: | ---: | ---: |
| `alone` | No tools (weights only) | `0/24` | `2/24` | `115` |
| `memory` | Dated stale note in context | `0/24` | `21/24` | `159` |
| `memfetch` | Stale note + raw fetch_url | `11/24` | `7/24` | `2,557` |
| `fetch` | Raw fetch_url (3 overflowed) | `18/24` | `0/24` | `5,334` |
| `TIDED` | **Bounded MCP + fresh_as_of (24/24)** | `21/24` | `0/24` | `1,932` |

<sub>TABLE 1 — LIVE EXTERNAL FACTS (QWEN3-30B-A3B CPU, 24 ROWS/ARM) · BOUNDED READS BEAT STALE MEMORY</sub>

</details>
<!-- markframe:block:memory-proof:end -->

<!-- markframe:block:grounding-tip:start -->
<p align="center">
  <a href="./docs/user/grounded-small-models.md">
    <picture><source media="(prefers-color-scheme: dark)" srcset="./brand/readme/callout-grounding-tip.svg"/><source media="(prefers-color-scheme: light)" srcset="./brand/readme/callout-grounding-tip-light.svg"/><img src="./brand/readme/callout-grounding-tip.svg" width="100%" alt="TIP: Reproduce the stale-memory trap vs. TIDED on your own local model"/></picture>
  </a>
</p>
<!-- markframe:block:grounding-tip:end -->

<!-- markframe:block:sec-status:start -->
<a id="status"></a>
<p align="center">
  <picture><source media="(prefers-color-scheme: dark)" srcset="./brand/readme/section-sec-status.svg"/><source media="(prefers-color-scheme: light)" srcset="./brand/readme/section-sec-status-light.svg"/><img src="./brand/readme/section-sec-status.svg" width="100%" alt="04 -- Status"/></picture>
</p>
<!-- markframe:block:sec-status:end -->

<!-- markframe:block:status-kpis:start -->
<p align="center">
  <picture><source media="(prefers-color-scheme: dark)" srcset="./brand/readme/stats-status-kpis.svg"/><source media="(prefers-color-scheme: light)" srcset="./brand/readme/stats-status-kpis-light.svg"/><img src="./brand/readme/stats-status-kpis.svg" width="100%" alt="VERIFIED LOCAL GATE -- Phases Met: M0–M2.8, Race Tests: 14 / 14, Static Targets: 3 OS, Token Spread: &lt; 2 : 1"/></picture>
</p>
<!-- markframe:block:status-kpis:end -->

Verified 2026-12-18 via full host `sh hack/ci.sh` (`darwin/arm64`, Go 1.27, exit 0, zero leaked
processes, real `graphula` binary): M0, M1, M2.0, M2.3 (bounded reference upkeep), M2.4 (bounded
news references), M2.5 (structural HTML5 page-component extraction), M2.6 (modular crawler core
modes), M2.7 (decoupled formula-gate feature export and `tided gate`), and M2.8 (bounded source
discovery, BYOK seed search `R-51`, atomic `-mode probe`, `robots.txt` outcome classification,
404 relocation recovery, bounded digging, and stateless `tided gate -input -` routing) are done;
M2 fetch isolation and politeness pass `hack/acceptance/m2.sh` (`M2: met`) and `go test -race ./...`
across all 14 packages; umbrella M2 remains `in_progress` while `R-38` auth headers, a
corporate-root TLS fixture, and `news`/`upkeep` worker isolation remain open follow-ups; M3
packaging is pending lab verification. Every read envelope carries `sha256`, `source`,
`content_type`, binary withholding, and `tided_grep` enforces `tokens_per_day` refusals (R-15).

Delivery state: [docs/PHASES.md](docs/PHASES.md) · Discovery spec: [docs/design/discovery.md](docs/design/discovery.md) ·
Portable Agent Skill: [skills/tided-discover/SKILL.md](skills/tided-discover/SKILL.md) ·
Multi-agent & local HF guide: [docs/user/local-models-and-agents.md](docs/user/local-models-and-agents.md) ·
Pluggable drivers: [docs/design/pluggable-drivers.md](docs/design/pluggable-drivers.md) ·
Setup review: [docs/setup-review.md](docs/setup-review.md) ·
Roadmap: [ROADMAP.md](ROADMAP.md) · Design: [docs/DESIGN.md](docs/DESIGN.md) ·
Requirements: [docs/REQUIREMENTS.md](docs/REQUIREMENTS.md) ·
Decisions: [docs/decisions/](docs/decisions/README.md).

<!-- markframe:block:sec-layout:start -->
<a id="layout"></a>
<p align="center">
  <picture><source media="(prefers-color-scheme: dark)" srcset="./brand/readme/section-sec-layout.svg"/><source media="(prefers-color-scheme: light)" srcset="./brand/readme/section-sec-layout-light.svg"/><img src="./brand/readme/section-sec-layout.svg" width="100%" alt="05 -- Layout"/></picture>
</p>
<!-- markframe:block:sec-layout:end -->

| Path | What |
|---|---|
| `docs/DESIGN.md` | architecture, verified platform constraints, wire schemas, repository boundaries, risks, verification |
| `docs/REQUIREMENTS.md` | numbered requirements tied to phases and design sections |
| `docs/PHASES.md` | phase ledger (YAML authoritative), one proving command per phase |
| `docs/decisions/` | open-source decision records: DR-001 clean-room, DR-002 Go static binary & worker boundary, DR-003 open-source scope & wire contracts, DR-006 structural capture & policy export |
| `docs/design/` | subsystem specs (`discovery.md`, `m2-fetch-isolation.md`, `pluggable-drivers.md`, `page-components.md`, `crawler-core-modes.md`, `formula-policy-gates.md`, `statutory-source-monitoring.md`, `news-reference-module.md`, `reference-upkeep.md`) |
| `docs/user/` | quickstart, core concepts, multi-agent & local HF setup (`local-models-and-agents.md`), extending the core (`extending.md`), grounding small local models (`grounded-small-models.md`), and limitations guides |
| `skills/` | portable open Agent Skill (`skills/tided-discover/SKILL.md`) for Claude Code, Codex, and Antigravity |
| `examples/` | ready-to-inspect templates, search/driver stubs, manifests, and Graphula policy packs (`crawler-core-template/`, `policy-gate/`, `us-federal-tax/`, `news/`) |
| `harness/` | reference local-model loop, task fixtures, and measured rows |
| `hack/acceptance/` | one gate script per phase; skeletons stay red until the real script lands |
| `hack/ci.sh` | single local commit gate (check, fmt, vet, 3-OS build, race tests, `phases.json` gates, DCO) |
| `hack/check.sh` | scrub and brand gate run before every commit |
| `brand/` | hammerhead mark, README SVG modules (`brand/readme/`), and icon motion studies |
| `cmd/`, `internal/` | Go CLI, daemon, MCP server, search, discovery, fetcher, policy, store, upkeep, and news packages |
| `LICENSE` | Apache License 2.0 |

<!-- markframe:block:sec-contributing:start -->
<a id="contributing"></a>
<p align="center">
  <picture><source media="(prefers-color-scheme: dark)" srcset="./brand/readme/section-sec-contributing.svg"/><source media="(prefers-color-scheme: light)" srcset="./brand/readme/section-sec-contributing-light.svg"/><img src="./brand/readme/section-sec-contributing.svg" width="100%" alt="06 -- Contributing"/></picture>
</p>
<!-- markframe:block:sec-contributing:end -->

Licensed under [Apache-2.0](LICENSE). See [CONTRIBUTING.md](CONTRIBUTING.md),
[GOVERNANCE.md](GOVERNANCE.md), [MAINTAINERS.md](MAINTAINERS.md),
[CODE_OF_CONDUCT.md](CODE_OF_CONDUCT.md), [SECURITY.md](SECURITY.md), [DCO](DCO),
[CHANGELOG.md](CHANGELOG.md), and [AGENTS.md](AGENTS.md). Commits follow Conventional Commits,
one thing per commit, signed off (`git commit -s`), and must pass `sh hack/ci.sh` locally.

The mascot is a hammerhead. It sees from every side, reports what it saw, and does not tell you what
it means.

---

<div align="center">

<sub>Visual modules rendered with [markframe](https://github.com/grassclaw/markframe)</sub>

</div>
