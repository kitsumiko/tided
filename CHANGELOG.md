# Changelog

All notable changes to TIDED (`tided-io/tided`) are documented here. No public release tag exists
yet; delivery state is tracked in [docs/PHASES.md](docs/PHASES.md).

## [Unreleased]

### Added
- **M0 / M1 keeper core:** static `CGO_ENABLED=0` CLI, daemon, `tided.toml` manifests, shared-source
  deduplication, folder/feed/page/raw/json shapes, per-harness UTC daily read budgets (R-14, R-15),
  MCP stdio server (`resources/list`, `resources/read`, `tided_list`, `tided_read`, `tided_grep`),
  and reference local-model harness (`harness/`).
- **Subsystems:** `internal/robots` (`robots.txt` + `Crawl-delay`), `internal/upkeep` (M2.3 bounded
  local reference upkeep), `internal/news` (M2.4 bounded news modules), atomic version staging and
  advisory file locking in `internal/store`, `shape = "links"`, and `tided status -json`.
- **Read-path hardening:** `sha256`, `source`, `content_type`, and binary payload withholding in
  read envelopes; omitted zero timestamps in `tided_list`; `tided_grep` R-15 daily budget refusal
  without charging invalid regex errors.
- **M2 fetch isolation and politeness:** isolated `tided fetch-worker` subprocess with stripped
  environment, temp workdir, and bounded stdout/stderr pipes; `shape = "pages"` link-walk with
  `include`/`exclude` filters; `host_interval` and `max_concurrent` per-origin pacing; HTML5
  boilerplate stripping before content hashing; fail-closed headless Chrome/Chromium `render = true`
  (`errored: no browser`); pluggable driver wire spec (`docs/design/pluggable-drivers.md`).
- **Local CI gate and governance:** `sh hack/ci.sh` dispatching `hack/acceptance/phases.json`,
  `AGENTS.md`, `CONTRIBUTING.md`, `GOVERNANCE.md`, `MAINTAINERS.md`, `CODE_OF_CONDUCT.md`,
  `SECURITY.md`, `DCO`, `.github/CODEOWNERS`, issue/PR templates, and `docs/user/`.

### Changed
- Scoped `tided-io/tided` strictly to the open-source keeper, reference harness, and modular
  `fetch-worker` driver contracts ([DR-003](docs/decisions/DR-003-open-source-scope-and-contracts.md)).
