# TIDED — agent rules

This file routes coding agents to the repository rules and local proof gate. It pairs with [CLAUDE.md](CLAUDE.md).

## Start here
1. Read [CLAUDE.md](CLAUDE.md), [README.md](README.md), [docs/DESIGN.md](docs/DESIGN.md), [docs/REQUIREMENTS.md](docs/REQUIREMENTS.md), and [docs/PHASES.md](docs/PHASES.md).
2. Check [CONTRIBUTING.md](CONTRIBUTING.md) before opening a pull request or committing.
3. Run `sh hack/ci.sh` locally before claiming green. There are no hosted `.github/workflows/` files; `hack/ci.sh` is the proof of record.

## Hard rules
- **Identity:** Push only under `veronaimars` via the `github-veronaimars` SSH alias. No real names, personal emails, private paths, or vault paths anywhere in the repository.
- **Clean-room (DR-001):** Everything here is written from public sources (with a URL per claim) or TIDED's own fetches. Never name a partner, sponsor, or employer; people are handles only.
- **Brand rule (`hack/brand.py`):** Write **TIDED** in uppercase in prose; use lowercase `tided` only for commands, file names (`tided.toml`, `tided.sock`), module paths, repository slugs, and domains (`tided.io`).
- **Commits & PRs:** Conventional Commits (closed set: `feat`, `fix`, `docs`, `test`, `refactor`, `perf`, `build`, `ci`, `chore`), imperative lowercase subject ≤ 72 chars, one thing per commit (no "and" in subjects), explicit path staging only, `git commit -s` (DCO sign-off), zero co-author or attribution trailers.
- **Verification posture:** Mark every factual claim verified (how, when), reported (by whom), or inferred (from what). "Not run (why)" is legal; "should pass" is not.
- **Ledger & gates:** `docs/PHASES.md` YAML is authoritative; `hack/acceptance/phases.json` maps every phase to its script. A significant subsystem gets a spec in `docs/design/` before its code merges. Decision records in `docs/decisions/` are numbered once and never renumbered.
- **Positioning hierarchy:** Lead with (1) **fresh, bounded context for agents & pipelines on your machine**, powered by (2) **a modular core** (modes, HTML5 lenses, pluggable seams, hop-0 `304`s), with (3) **built-in polite discovery & self-healing** stopping context from breaking and fixing it when sources move. Do not frame open TIDED as a standalone scraper-repair utility.
- **Licence:** Public Apache-2.0 repository (`LICENSE`, DCO sign-off required; see `docs/decisions/DR-003-open-source-scope-and-contracts.md`).
