# Statutory and regulatory source monitoring integration

Status: **implemented local slice (fixture-tested)**, verified 2026-12-03 (`sh hack/ci.sh` GREEN).
Built on TIDED's manifest, keeper, isolated `tided fetch-worker` subprocess (M2.1-d1),
`robots.txt`/politeness and conditional-GET (`If-None-Match`, `If-Modified-Since`, HTTP 304)
fetcher, `shape = "links"` hyperlink extractor, optional fail-closed headless render tier
(`render = true`, M2.1-d4), `tided status -json`, freshness-envelope, and bounded-read contracts
(`internal/fetch/`, `internal/manifest/manifest.go`, `internal/envelope/envelope.go`,
`cmd/tided/status.go`). External UI clients and optional remote execution adapters remain outside
this open repository ([DR-003](../decisions/DR-003-open-source-scope-and-contracts.md)).

Development remains independent and clean-room under
[DR-001](../decisions/DR-001-independent-and-clean-room.md): TIDED contains no downstream
rule-engine code or legal interpretation, and downstream source archives remain runnable
standalone without TIDED installed.

---

## 1. Purpose

Statutory and regulatory rule engines and public-law archives pin exact publisher bytes,
SHA-256 checksums, release identifiers, and statutory subdivisions for every rule edition.
Checking publisher discovery indexes by hand does not scale across annual Code editions,
mid-year public laws, retroactive amendments, and agency guidance updates.

TIDED supplies the **observation and freshness layer**: it polls declared official publisher
discovery pages politely on a schedule (`robots.txt`, per-origin rate limiting, and
`[budget] bytes_per_fetch` enforcement), stores a new version only when normalized observed
content changes, emits deterministic machine-readable status (`tided status -json`), attaches
`fresh_as_of` and `changed_since` timestamps to every bounded CLI or MCP read, and preserves
the last known-good snapshot when an upstream host fails.

---

## 2. Responsibility boundary

| Layer | Owner | Responsibilities | Explicitly out of scope |
|---|---|---|---|
| **Observation & freshness** | TIDED keeper (`tided`) | Polite scheduled polling (`robots.txt`, per-origin interval, `bytes_per_fetch`), chrome-resilient link index extraction (`shape = "links"`), content-addressed version history, `tided status -json`, bounded CLI and MCP reads with freshness envelopes | Downloading multi-megabyte binary archives into MCP context; computing statutory diffs; legal applicability; opening PRs or editing downstream repos |
| **Artifact pinning & diffing** | Downstream source archive | Extracting candidate release identifiers from bounded TIDED reads, byte-exact retrieval and SHA-256 verification of official XML, HTML, and PDF artifacts, subdivision-level diffs, idempotent consumer cursors, append-only manifests | Always-on scheduling or cross-project freshness daemon |
| **UI visibility (optional)** | External status client (**separate repo**) | Read-only Jobs view of scheduled project health, last/next fetch, errors, and changed discovery modules | Owning fetch schedules, mutating downstream repos, or executing shell commands from source text |
| **Legal review & rule release** | Human domain & code-owner reviewers | Confirming effective dates, transition clauses, statutory interpretation, and rule adoption | Automated promotion without human sign-off |

Source pages and publisher feeds are **untrusted reference data**. Observed text cannot
modify `tided.toml`, authorize new hosts, trigger shell commands, or act as agent
instructions. Acquisition and change detection require no language model.

---

## 3. Declared manifest and shapes (implemented)

The runnable example in
[`examples/us-federal-tax/tided.toml`](../../examples/us-federal-tax/tided.toml) declares
eight official U.S. federal discovery endpoints using TIDED's `shape = "links"` and
`shape = "feed"` contracts:

| Module | Official discovery URL | Shape | Publisher | Publication role |
|---|---|---|---|---|
| `olrc-uscode-downloads` | <https://uscode.house.gov/download.html> | `links` | Office of the Law Revision Counsel | U.S. Code Title 26 USLM XML release points |
| `olrc-classification-tables` | <https://uscode.house.gov/classification/tables.html> | `links` | Office of the Law Revision Counsel | Recent public laws affecting codified sections |
| `irs-irb` | <https://www.irs.gov/irb> | `links` | Internal Revenue Service | Internal Revenue Bulletin published guidance |
| `irs-prior-year-forms` | <https://www.irs.gov/forms-pubs/prior-year> | `links` | Internal Revenue Service | Prior-year tax forms and instructions |
| `govinfo-uscode` | <https://www.govinfo.gov/rss/uscode.xml> | `feed` | GPO (GovInfo) | Codified statute collection (U.S. Code RSS) |
| `govinfo-plaw` | <https://www.govinfo.gov/rss/plaw.xml> | `feed` | GPO (GovInfo) | Enacted public and private laws (RSS) |
| `govinfo-fr` | <https://www.govinfo.gov/rss/fr.xml> | `feed` | OFR / GPO (GovInfo) | Federal Register rulemaking notices and final rules (RSS) |
| `govinfo-cfr` | <https://www.govinfo.gov/rss/cfr.xml> | `feed` | OFR / GPO (GovInfo) | Annual Code of Federal Regulations (RSS) |

All eight modules use `schedule = "24h"` (Go `time.ParseDuration` syntax) and shared project
ceilings (`bytes_per_fetch = "4MB"`, `bytes_per_read = "64KB"`, `tokens_per_read = 16384`,
`tokens_per_day = 400000`). Note that TIDED estimates tokens at 4 bytes/token (`(n+3)/4`), so
`tokens_per_read = 16384` aligns with `bytes_per_read = "64KB"` and avoids truncating ~33–39 KB
GovInfo RSS feeds.

### Why `shape = "links"` for HTML download and release indexes

- `shape = "page"` strips HTML tags (including `<a href="...">` URLs) and hashes visible page
  text, which drops archive URLs and churns on banner/footer edits.
- `shape = "links"` parses HTML `<a href="...">` elements, resolves relative URLs against
  the fetched URL (respecting `<base href>`), strips fragments, skips non-HTTP(S) schemes,
  normalizes link text whitespace, deduplicates, and sorts lines deterministically:
  ```text
  <resolved_url>\t<normalized_text>\n
  ```
  Cosmetic edits outside hyperlinks (banners, timestamps, nav text, footers) leave the
  canonical bytes and `content_sha256` identical, so `versions` and `changed_since` do not
  churn. Adding or updating a release `.zip` or PDF link advances `versions`, updates
  `content_sha256`, and records `changed_since`.

### Why discovery indexes rather than full Title 26 XML inside `tided.toml`

An uncompressed Title 26 USLM XML release is tens of megabytes — larger than TIDED's fetch
ceiling and unsuitable for bounded text reads. TIDED monitors the compact discovery indexes;
when a new release link appears, the downstream intake pipeline downloads and fingerprints
the full official XML, HTML, or PDF artifact locally.

### HTTP-only default for client-rendered collection pages

`examples/us-federal-tax/tided.toml` defaults to HTTP-only fetching (`render = false`). Static
HTML index pages (such as House OLRC `download.html`, `classification/tables.html`, and
server-rendered IRS indexes) work directly with `shape = "links"`. GovInfo's browser collection
routes (`/app/collection/*`) render package lists strictly via client-side JavaScript (zero
`<a href>` entries in initial HTML), so the example monitors GovInfo's official `/rss/*.xml`
feeds using `shape = "feed"` (with `Last-Modified` / HTTP `304` revalidation). Sites that lack
feeds can opt into `render = true` (requiring local Chrome/Chromium; fails closed with
`errored: no browser` when absent).

---

## 4. Integration workflow and contracts

### Step 1: Run TIDED in an isolated store (one-shot or daemon)

From the TIDED repository root with Go available:

```sh
CGO_ENABLED=0 go build -o build/bin/tided ./cmd/tided
cd examples/us-federal-tax
export TIDED_HOME="$(mktemp -d)"

# One-shot baseline fetch (does not start a background daemon)
../../build/bin/tided sync -once

# Inspect deterministic machine-readable status (with content_sha256 and bytes)
../../build/bin/tided status -json

# Read a bounded slice with the freshness envelope attached
../../build/bin/tided read olrc-uscode-downloads -max-bytes 16384

# Search within extracted links for a specific title or release point
../../build/bin/tided grep olrc-uscode-downloads "usc26"

# Expose the project to a coding or review agent over MCP stdio
../../build/bin/tided mcp
```

### Machine-readable status contract (`tided status -json`)

`tided status -json [-project P]` emits a deterministically ordered JSON array of module
records (`[]` when empty; `errors` is always `[]` when clean; unset timestamps and
`content_sha256` are `""`):

```json
[
  {
    "project": "us-federal-tax-index",
    "name": "olrc-uscode-downloads",
    "source": "https://uscode.house.gov/download.html",
    "uri": "tided://us-federal-tax-index/olrc-uscode-downloads/index",
    "shape": "links",
    "schedule": "24h",
    "versions": 1,
    "fresh_as_of": "2026-12-01T00:00:00Z",
    "changed_since": "",
    "stale": false,
    "last_attempt": "2026-12-01T00:00:00Z",
    "next_attempt": "",
    "content_sha256": "<64-hex-sha256-of-stored-content>",
    "bytes": 4096,
    "errors": []
  }
]
```

Every `tided read` and MCP `resources/read` returns the JSON freshness envelope defined in
`internal/envelope/envelope.go` (`uri`, `source`, `sha256`, `content_type`, `binary`,
`fresh_as_of`, `changed_since`, `stale`, `last_attempt`, `next_attempt`, `errors`, `bytes`,
`tokens_estimate`, `truncated`, `refused`, `content`).

### Step 2: Detect changes and hand off idempotently to a downstream archive

1. **Fail closed on stale or errored keeper state:** A downstream consumer reads
   `tided status -json`. If `stale == true` or `len(errors) > 0`, it refuses to emit a
   "no upstream change" attestation and leaves prior pinned records untouched.
2. **Keep consumer acknowledgement separate from TIDED's store:** Following
   [reference-upkeep.md](reference-upkeep.md), the downstream archive maintains its own
   consumer cursor or pinned manifest set; TIDED never writes into the downstream repository.
3. **Key downstream proposals on immutable upstream artifact identity:** When
   `content_sha256` or `versions` advances, the consumer extracts candidate release URLs from
   bounded `tided read` output, downloads and hashes the official XML/HTML/PDF bytes locally,
   and derives a deterministic delivery key from the upstream release identifier and raw-byte
   SHA-256. Retrying the same delivery produces one review proposal while preserving all prior
   release manifests verbatim so earlier editions remain reproducible.

### Step 3: Fetch enforcement, failure, and retry behavior

- `internal/fetch` checks `robots.txt` per origin (including across redirects), enforces
  per-origin pacing and `Crawl-delay` ceilings, sends conditional `If-None-Match` /
  `If-Modified-Since` validators on revalidation against the original origin only (handling HTTP
  `304 Not Modified` without bumping versions or `changed_since`), refuses embedded URL
  credentials and `https`-to-`http` downgrades, and fails closed when a response exceeds the
  project's `[budget] bytes_per_fetch` limit.
- If a publisher returns HTTP 5xx/4xx, times out, exceeds `bytes_per_fetch`, or is blocked
  by `robots.txt`, TIDED retains the previous stored snapshot unchanged, keeps its original
  `fresh_as_of` and `content_sha256`, records the error in `errors`, and immediately reports
  `stale: true` until a subsequent fetch succeeds.

---

## 5. Offline synthetic fixture acceptance

`hack/acceptance/statutory_sources.sh` proves the local end-to-end loop offline against a
local HTTP fixture server serving synthetic discovery pages (zero live publisher dependency):

| Event | Expected outcome |
|---|---|
| First `tided sync -once` against synthetic discovery index (`shape = "links"`) | Baseline stored (`versions = 1`), `fresh_as_of` set, `changed_since = ""`, `content_sha256` matches `tided read`, resolved `.zip` URL present |
| Conditional refetch (`If-None-Match` / `If-Modified-Since` → HTTP 304) | `fresh_as_of` refreshed, `versions` stays `1`, `changed_since` stays `""`, `content_sha256` unchanged, zero validators sent to `/robots.txt` |
| Cosmetic HTML chrome edit (banner, timestamp, footer) + `tided fetch -force` | `versions` stays `1`, `content_sha256` identical, `changed_since` stays `""` |
| New synthetic `.zip` release link added + `tided fetch -force` | `versions` increments to `2`, `content_sha256` updates, `changed_since` set, `tided read` shows new resolved `.zip` URL |
| Synthetic index returns HTTP 503 | Fetch fails closed; `stale: true`; previous `versions`, `fresh_as_of`, and `content_sha256` preserved; `errors` populated |
| Response exceeds `[budget] bytes_per_fetch` | Fetch fails closed; `stale: true`; previous snapshot preserved; `errors` records byte-limit failure |
| Synthetic `robots.txt` disallows path | Fetch blocked cleanly; `stale: true`; previous snapshot preserved; `errors` records `robots.txt` block |
| Healthy HTTP 304 recovery + `tided mcp` (`resources/read` and bounded `tided_read`) | `errors` clears and `stale` returns to `false`; bounded JSON envelope includes `uri`, `fresh_as_of`, `changed_since`, `stale`, `bytes`, `tokens_estimate`, `truncated` |

---

## 6. Remaining proposed extensions (not yet implemented)

1. **Manifest-selected external drivers & CDP status fidelity (M2 follow-up / M5):** Support
   `driver = "..."` in `tided.toml` for external Playwright/Selenium adapters and HTTP-status
   distinction on rendered pages (`docs/findings-m2.md`).
2. **External read-only status UI (separate repository):** Surface a read-only project status row
   powered by `tided status -json`, without granting write authority over downstream repositories.
3. **Optional isolated execution adapter (later):** Keep local single-machine execution as
   the default; if recurring fetches later run in an external worker, keep the runner behind
   an optional adapter returning retrievable bytes and provenance to the local TIDED store.
