# News reference module

**User direction, 2026-11-18:** build around TIDED's keeper and bounded-read contract.
Development remains independent under DR-001.

**Verified, 2026-11-18:** `shape = "news"` supports scheduled refresh, retained article
revisions and raw evidence, and CLI/MCP reads. `hack/acceptance/news.sh` proves the fixture
workflow. General M2 process isolation remains open.

## Responsibility boundary

The acquisition adapter owns URL scope, requests, robots checks and limits. The news module owns
publisher-item identity, extraction, revisions and evidence. The keeper owns scheduling, snapshot
publication, freshness and bounded reads. Consumers own relevance, cross-publisher story grouping,
summaries, urgency, review and delivery.

Source text is untrusted reference data. It cannot change configuration, authorize an origin,
invoke tools or become instructions. Acquisition and extraction use no model.

## Run it

From the repository root, with Go available:

```sh
go build -o build/bin/tided ./cmd/tided
cd examples/news
export TIDED_HOME="$(mktemp -d)"
../../build/bin/tided sync -once
../../build/bin/tided read openssf
../../build/bin/tided mcp
```

This uses an isolated store. `sync -once` applies the manifest and fetches due modules without
starting a daemon. Ordinary `sync` starts the existing keeper daemon after a successful pass.
`fetch -project news-example -force` rechecks articles except during a persisted retry delay.
News refresh currently requires macOS or Linux; Windows reports unsupported locking.

**Verified public-source smoke check, 2026-11-18:** [OpenSSF's RSS feed](https://openssf.org/feed/)
and its first two linked articles returned readable content through the module. Stored CLI reads
reported two revisions with complete article JSON. This was a temporary-store one-shot check, not
ongoing enrollment or a publisher SLA. The fixture gate needs no external site.

## Manifest

The [runnable example](../../examples/news/tided.toml) declares one feed per module:

```toml
[project]
name = "news-example"

[[module]]
name = "openssf"
source = "https://openssf.org/feed/"
shape = "news"
schedule = "6h"

[module.news]
max_items = 2
max_retained_items = 10
max_revisions = 3
min_interval = "1s"

[budget]
bytes_per_fetch = "2MB"
bytes_per_read = "32KB"
tokens_per_read = 8000
tokens_per_day = 400000
```

Inputs are RSS, Atom, RDF/RSS, or a direct HTML article. Each selected linked article is fetched
even when its feed entry is unchanged. Select the first unique permitted entries in feed order,
up to `max_items`. Feed ordering does not establish importance or completeness.

| Option | Default | Accepted values |
|---|---|---|
| `max_items` | 5 | 1–25 articles per refresh |
| `max_retained_items` | 20 | At least `max_items`, at most 100 |
| `max_revisions` | 3 | 1–10 per item |
| `min_interval` | `1s` | 1 ms–1 minute between origin requests within a refresh |
| `allowed_origins` | Source origin only | Additional exact HTTP(S) origins, including port |
| `article_selector` | Automatic | `article`, `main` or `#element-id` |

Automatic extraction requires one outer `article`, or one `main` if no article exists. An
explicit selector must match exactly one element. Supported non-content elements (scripts,
navigation, forms and others) are omitted. HTML must be UTF-8 with at least 80 readable bytes.
Ambiguous, unsupported or excessively short content fails without a whole-page fallback.

Source URLs and redirects use HTTP(S), contain no credentials, and stay within configured origins.
Scheme and port are part of the boundary. Canonical links remain assertions, never authorization
to fetch or merge records. Authenticated, browser-rendered and PDF sources, and arbitrary index
traversal, are outside this slice.

## Acquisition and failure

The adapter uses TIDED's shared robots parser, checks each destination, applies per-refresh origin
pacing and supported crawl delay, and permits at most five response hops. Robots responses other
than success, 404 or 410 fail closed, including redirects. No cookies or ambient proxy settings.

| Bound | Behavior |
|---|---|
| Response body | Minimum of project `bytes_per_fetch` and 2 MiB |
| Robots body | Also capped at 512 KiB |
| Downloaded bodies per refresh | 32 MiB, including robots and redirects |
| Requests per refresh | 64, including robots and redirects |
| HTTP request / refresh context | 30 seconds / 3 minutes |
| Readable article | 128 KiB; excess fails |
| Complete retained snapshot | 32 MiB; excess fails |

429/503 honors parsed `Retry-After`, with a minimum one-minute delay. Other failures also defer
one minute. Delay survives restarts; `-force` cannot bypass it. A failed selected article fails
the refresh: previous content, `last_success` and `fresh_as_of` remain. Read envelopes expose
`last_attempt`, `errors`, `next_attempt` and `stale = true`. Success clears failure state.
A nonempty feed with no usable candidates fails. Preselection exclusions appear under `skipped`,
capped at 25 records.

An OS file lock serializes writers per module. State files and complete version directories
publish by rename. Readers ignore staging. A crash can leave ignored staging or freshness state
that conservatively lags a completed version. This is not a transactional database or a
power-loss durability guarantee.

Pacing is local to one refresh, not shared across modules/processes. Parsing runs in the keeper;
network timeouts do not isolate a crashing parser. General process/network sandboxing remains M2.

## Stored contract

The default `index` is JSON: schema `tided.news/v1`, source, effective limits, monotonic
`sequence`, `pruned_through`, retained items and skipped candidates. It does not concatenate
raw captures.

Each item records identity derived from source plus publisher ID (explicit URL fallback), URL,
title, available publisher dates, semantic hash, latest change sequence and newest-first revision
paths. `selected_this_refresh` is true only for articles checked in the last successful refresh.
Retained false entries were not rechecked: module freshness is not their observation time.

Revisions live at `items/<item-id>/revisions/<sequence>-<hash>.json` and include:

- `observed_at`, requested/observed URLs, redirects and asserted publisher canonical URL.
- Title, available author, readable text, extractor version and semantic hash.
- `published` and `publisher_updated` as publisher strings with `date_sources`; absent
  values stay absent. Supported article metadata takes priority over feed metadata. Precision
  and timezone are never invented.
- `article_capture` and `discovery_capture`: content-addressed raw response-body paths.
- Sequence, revision ID and `previous_revision`.

The semantic hash includes extracted content/metadata, locations, date attribution and extractor
version, excluding retrieval time and page chrome. Unchanged articles keep their original revision
evidence. Corrections, including A → B → A, create new sequences. Raw captures prove evidence for
that revision, not every transport request.

Keep the configured revision count. Retain current selections first, then other items by latest
change, up to the item limit. Missing entries do not prove withdrawal; an empty feed selects none
while retaining history. Drop evidence unreferenced by retained revisions. The keeper retains two
complete news snapshots, up to 64 MiB payload plus index overhead and staging. Generic module
retention is unchanged. Interrupted staging cleanup is not implemented.

`pruned_through` is the greatest removed sequence. Consumers behind it must rescan the inventory
rather than assume complete history. Prior-revision pointers may refer to expired evidence.
This is bounded history, not an indefinite archive or delivery receipt.

## Read interface

```sh
tided read openssf
tided read openssf -path items/ITEM/revisions/REVISION.json
tided read openssf -path captures/HASH.raw -start 0 -max-bytes 4096
tided status -project news-example
```

Use actual paths from the index/revisions. Reads use the existing freshness/budget envelope.
Assemble truncated JSON slices before parsing. Explicit paths work through `tided_read` and MCP
resources. Resource lists register at MCP startup; `tided_read` resolves new paths during a
session. Expired evidence fails explicitly. Reads never fetch, acknowledge review or send messages.

Consumers can keep independent last-seen sequences. Dedicated cursor/change-list, review
acknowledgment and immutable export-adapter APIs remain future work. Existing folder modules expose
selected external files without validating this news schema.

## Verification and remaining scope

**Verified, 2026-11-18:** `hack/acceptance/news.sh` covers synthetic RSS/Atom/RDF and direct
articles, date provenance, unchanged chrome, corrections under unchanged feeds, reversion, missing
entries, scope/redirects/robots, selectors, malformed/oversized content, evidence integrity,
retention, failure preservation, persisted retries, scheduling and CLI/MCP bounded reads.
`go test -race -count=1 ./...` passed.

This does not complete the general crawler core, full site coverage, story clustering,
summarization, ranking, exposure assessment, publishing or downstream packaging policy. Keep code, fixtures,
catalogs, credentials, data and releases independently owned. External producers integrate through
selected data under explicit contracts, not source imports or shared mutable databases.
