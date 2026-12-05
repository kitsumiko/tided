# Setup Review

This file compares TIDED's project setup with the k3sm baseline under `method.programs` v1.1. It
is the single setup comparison record for `tided-io/tided`; delivery work stays in
[docs/PHASES.md](PHASES.md).

| | |
|---|---|
| Standard | `method.programs` v1.1 (effective 2026-11-11): six baseline responsibilities and two setup verdicts (`baseline assembled`, `baseline demonstrated`) |
| Reference | `k3sm-io/k3sm` at `8429efe09bf880ac847df6a335db9f51022b8efe` (2026-11-10), inspected 2026-11-11; `k3sm.io` observed 2026-11-17 |
| Project revision reviewed | `tided-io/tided` open-core baseline (verified 2026-12-02 via full host `sh hack/ci.sh` on macOS `darwin/arm64`, Go 1.27; DR split and history scrub verified 2026-12-03); `tided-io/tided.io` static preview (`main`, adding `/bot` and removing pre-release claims) |
| Reviewed by | `@veronaimars` (maintainer self-review; independent outside review pending) |
| Overall verdict | **Baseline assembled (private preview). Not yet baseline demonstrated** (pending public/tagged release, fresh-VM M3 install, and public site publish). |

## The standard in brief

The baseline checks six responsibilities: public first-use path; design and challenged assumptions;
repository boundaries and contracts; roadmap -> phases -> gates; contributor journey and
governance; release and documentation consistency. Each row is rated `missing`, `described`, or
`demonstrated`.

- **Baseline assembled:** all six responsibilities are mapped, documents are substantive, internal
  links resolve, and unfinished work is honestly represented.
- **Baseline demonstrated:** additionally requires a working first user journey on an accessible
  preview or release, a reproducible contributor path, functioning acceptance dispatch, honest
  manual-test status, and published site parity.

## Scope

- **Owner:** `@veronaimars` (sole founding maintainer; [MAINTAINERS.md](../MAINTAINERS.md)).
- **Readers:** developers running coding agents or local models, verification-pipeline operators,
  invited reviewers, and contributors.
- **Repositories:** `tided-io/tided` (open core: keeper CLI, daemon, MCP server, `fetch-worker`
  contract, standard open drivers, reference harness; private until M6 Apache-2.0 launch under
  [DR-003](decisions/DR-003-open-source-scope-and-contracts.md)) and `tided-io/tided.io` (public
  static preview and `/bot` User-Agent notice). External UI clients and custom drivers live in
  separate repositories.
- **First user task (M0):** declare a source, keep it current, and read it with `fresh_as_of`,
  `changed_since`, `sha256`, `source`, and `content_type` attached.

## Comparison

| Baseline responsibility | k3sm reference | Project artifact | Evidence / revision | Verdict | Gap or required difference |
|---|---|---|---|---|---|
| Public first-use path | `k3sm.io` home, `/docs/`, `/tutorials/`, `/releases/`; `README.md`, `docs/user/` | `tided-io/tided.io` (`index.html`, `bot/index.html`); [README.md](../README.md); [docs/user/quickstart.md](user/quickstart.md), [concepts.md](user/concepts.md), [limitations.md](user/limitations.md) | Offline copy-paste `folder` workflow verified in `README.md`; `m0.sh`/`m1.sh`/`m2.sh`/`upkeep.sh`/`news.sh`/`statutory_sources.sh` pass on host (`sh hack/ci.sh`, 2026-12-02); `tided.io` preview removes all pre-release download/price claims and adds `/bot` | described | `tided-io/tided` remains private until M6 (public GitHub link returns 404 to unauthenticated visitors until public switch); full web `/docs/` and `/releases/` routes wait for M3/M6 release. |
| Design and challenged assumptions | `docs/DESIGN.md` §1-§10; `docs/design/`; `docs/M0-spike.md` | [docs/DESIGN.md](DESIGN.md), [docs/findings-m0.md](findings-m0.md), [docs/findings-m2.md](findings-m2.md), `docs/design/` (`m2-fetch-isolation.md`, `pluggable-drivers.md`, `statutory-source-monitoring.md`, `news-reference-module.md`, `reference-upkeep.md`), `docs/decisions/` (DR-001..DR-003) | All component paths, schemas, DR-003 boundary, and `sh hack/ci.sh` gate reconciled 2026-12-02; facts labelled verified/constrained/excised; open follow-ups explicit | described | Independent outside design review is pending (noted explicitly in `docs/DESIGN.md`). |
| Repository boundaries and contracts | `docs/DESIGN.md` §6/§6a; repo-qualified `depends_on` | [docs/DESIGN.md](DESIGN.md) §6a, [DR-003](decisions/DR-003-open-source-scope-and-contracts.md), [docs/design/pluggable-drivers.md](design/pluggable-drivers.md) | Wire contracts (`tided.toml`, JSON read envelope, `tided status -json`, `fetch-worker` stdin/stdout JSON) documented and tested (`internal/fetch`, `internal/envelope`, `cmd/tided`, `hack/acceptance/statutory_sources.sh`) | demonstrated | External clients and custom drivers live in separate repositories; cross-repo version pinning begins when external drivers/clients ship. |
| Roadmap -> phases -> gates | `ROADMAP.md`, `docs/PHASES.md`, `hack/acceptance/phases.json`, `hack/ci.sh` | [ROADMAP.md](../ROADMAP.md), [docs/PHASES.md](PHASES.md), [hack/acceptance/phases.json](../hack/acceptance/phases.json), [hack/ci.sh](../hack/ci.sh), `hack/acceptance/{m0,m1,m2,m3,upkeep,news,statutory_sources}.sh` | Full host `sh hack/ci.sh` exited `0` (`==> [ci] GREEN`, 2026-12-02): `M0`, `M1`, `M2`, `M2.3`, `M2.4`, `statutory_sources` all PASS; `M3` reports `pending lab`; 10/10 packages pass `go test -count=1 -race -cover ./...`; zero leaked daemon/`http.server` processes | demonstrated | Umbrella M2 remains `in_progress` pending `R-38` env-var auth headers, corporate-root TLS fixture, and `news`/`upkeep` worker isolation; M3 lab gate remains manual pending fresh macOS VM run. |
| Contributor journey and governance | `CONTRIBUTING.md`, `GOVERNANCE.md`, `MAINTAINERS.md`, `CODE_OF_CONDUCT.md`, `SECURITY.md`, `DCO`, `.github/` | [AGENTS.md](../AGENTS.md), [CLAUDE.md](../CLAUDE.md), [CONTRIBUTING.md](../CONTRIBUTING.md), [GOVERNANCE.md](../GOVERNANCE.md), [MAINTAINERS.md](../MAINTAINERS.md), [CODE_OF_CONDUCT.md](../CODE_OF_CONDUCT.md), [SECURITY.md](../SECURITY.md), [DCO](../DCO), `.github/{CODEOWNERS,PULL_REQUEST_TEMPLATE.md,ISSUE_TEMPLATE/}` | Zero `.github/workflows/`; `sh hack/ci.sh` enforces `hack/check.sh`, `gofmt`, `go vet`, 3-OS `CGO_ENABLED=0` builds, `-race` tests, acceptance dispatch, and branch DCO sign-off; stacked feature branches prepared for PR review against `main` (verified via independent pre-push read-only audit) | described | PR stack lands onto `main` via GitHub PRs; no `LICENSE` / `NOTICE` file while repository remains private (`DR-003`); branch protection / required approvals configure at public launch when multiple maintainers exist. |
| Release and documentation consistency | Tagged release, `CHANGELOG.md`, `docs/user/limitations.md`, `/releases/` | [CHANGELOG.md](../CHANGELOG.md), [docs/user/limitations.md](user/limitations.md), aligned status blocks across `README.md`, `docs/DESIGN.md`, `docs/REQUIREMENTS.md`, `docs/PHASES.md` | All status blocks reconciled 2026-12-03 against open-source DR split and clean-room baseline; `CHANGELOG.md` uses honest `[Unreleased]` section with zero fabricated version tags | described | No tagged `v0.1` release, notarized macOS cask, or fresh-VM install check yet (M3/M6). |

## Traced claim (`R-15`: read or grep over budget returns a normal refusal envelope)

| Link | Record (verified 2026-12-02) | Holds? |
|---|---|---|
| Site | `tided.io` preview states "Exact, bounded MCP reads with SHA-256 provenance" and "product preview" (no premature release claims) | yes |
| README | Copy-paste quickstart + `## Status` explicitly states `tided_grep` enforces `tokens_per_day` refusals (R-15) | yes |
| User docs | [docs/user/concepts.md](user/concepts.md) documents all 4 `[budget]` ceilings and normal refusal envelope for both `tided_read` and `tided_grep`; [docs/user/limitations.md](user/limitations.md) states `tokens_estimate` is an estimate | yes |
| Requirement | [docs/REQUIREMENTS.md](REQUIREMENTS.md) R-14, R-15 (phase M1, design §6.2, §6.4) | yes |
| Design | [docs/DESIGN.md](DESIGN.md) §6.2 and §6.4 specify `"content": ""`, `"truncated": true`, `"refused": "tokens_per_day"` for reads and `tided_grep`, never an MCP error | yes |
| Phases | [docs/PHASES.md](PHASES.md) M1.3-d1..d3 and M1.3-a1 (`met: true`) | yes |
| Code & unit tests | `internal/envelope/envelope.go` (81.0% cover) and `internal/mcpserver/server.go` (77.6% cover) enforce `budget.Decide` on `resources/read`, `tided_read`, and `tided_grep` without charging invalid regex errors (`go test -count=1 -race -cover ./...`, PASS) | yes |
| Gate | `hack/acceptance/m1.sh` (dispatched by `sh hack/ci.sh`) passes `M1: met` exercising MCP daily refusal | yes |
| Release | No tagged public release yet (`CHANGELOG.md` `[Unreleased]`, M3/M6 pending) | pending release |

## Required differences from k3sm

| Difference | k3sm | TIDED | Reason |
|---|---|---|---|
| Co-author trailers | `CONTRIBUTING.md` allows `Co-authored-by:` | Zero co-author or attribution trailers on commits or PRs | Maintainer standing commit rule (`CONTRIBUTING.md`, `AGENTS.md`). |
| Local gate execution | Gate tools run in containers | `sh hack/ci.sh` runs directly with pinned Go 1.27+ and POSIX `sh` / `python3` | Single static Go binary with zero cgo/container build dependency (`DR-002`); containerized parity can be added when multi-contributor merges begin. |
| Licence while private | Public Apache-2.0 (`LICENSE`, `NOTICE`) | No `LICENSE` while private; Apache-2.0 at M6 public launch (`DR-003`) | Private pre-launch repository; invited read-only collaborators review before public licensing. |
| Merge approvals while solo | 1 approval, code-owner review, squash | Maintainer review and PR trail via `sh hack/ci.sh`; required-approval ruleset activates once a second write-holder joins | Single founding maintainer (`MAINTAINERS.md`). |

## Verdict

- **Baseline assembled: yes (for private collaborator preview).** All six responsibilities are
  mapped, substantive, internally consistent, and verified by `sh hack/ci.sh` (`==> [ci] GREEN`,
  2026-12-02) with honest representation of every unfinished M2 follow-up and M3/M6 milestone.
- **Baseline demonstrated: not yet.** Full demonstration requires publishing the `tided.io`
  preview, completing M3 notarized installation on a fresh macOS VM, and cutting the first public
  tagged release (M6).
