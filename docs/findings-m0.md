# M0.0 findings: what the spike learned

The spike is `cmd/tided` with `internal/store`, `internal/fetch`, `internal/envelope` and
`internal/mcpserver`, written 2026-11-10 in one sitting. Every claim here is marked verified (the
command), reported (the source) or inferred (from what). Dated 2026-11-10.

## Storage shape

Verified: the §6.5 layout works as written with one path per module. A version is a directory named
by its RFC 3339 time with an `index.json` of path → sha256, bytes, mimeType, and content-addressed
blobs. An unchanged fetch adds no version and moves no `changed_since`; a changed one adds a version
and sets `changed_since` to its time. Proved by the fixture run: two modules added, both fresh with
one version; after the schedule, STALE; after a page edit and a fetch, the edited module at two
versions with `changed_since` set and the other still at one (`tided status`, `tided read`, 2026-11-10
15:54 UTC, store under `$TIDED_HOME`).

Verified: on a live source that moves within a minute (a weather reading), the store caught the
change between `tided add` and a forced `tided fetch` seconds later: two versions, `changed_since`
set (`tided status -project usecases`, 15:55 UTC).

Inferred: version directories named by time sort correctly with `sort.Strings` only because the
format is fixed-width; a sub-second collision would land in one directory. Fine at M0; at M1 the
name should carry a sequence or the write should check for the directory.

## Diff cost

Verified: change detection is one sha256 over the fetched body, computed before any write, so an
unchanged fetch costs a hash and one small state write. Nothing diffs at the line level yet. The
`changed_since` field says that something changed, not what; the version pair holds the what.

Not done: a line diff between versions, which the changed-since test will want for "what changed",
and the retention prune (`keep_versions`, default 50). Both are M1.

## The MCP read contract

Verified with the official Go SDK v1.8.0 over stdio (`initialize`, `resources/list`, `resources/read`,
`tools/list`, `tools/call`, 2026-11-10 15:55 UTC): one resource per module at
`tided://<project>/<module>/index`, `mimeType` `application/json`, and the read returns one text
block holding the §6.2 envelope. The server advertises `resources` and `tools`; `logging` is added by
the SDK.

Verified: a tool surface beside the resources is needed, not optional. The local-model harnesses in
`harness/` speak tools only (an OpenAI-compatible chat server with `tools`), and they are the first
consumer. Three tools cover the use-case test: `tided_list`, `tided_grep` (regular expression per line,
40-line cap, freshness line first) and `tided_read` (byte slice with the envelope). The grep is what
turns a 49 KB list into one line of context; the read's `max_bytes` is what keeps a 1.8 MB catalog
to its first 200 bytes.

Reported: the design's `annotations.lastModified` on the resource is not set yet; the SDK's
`Resource` has an `Annotations` field and it is a one-line addition at M1.

## Token estimator

Not calibrated. `envelope.Estimate` is bytes/4. R-16 asks for a per-mimeType calibration against a
real tokenizer; the use-case rows record the server's own `usage` counts per task, which is the
calibration data once the `tided` arm has run. Until then `tokens_estimate` is labelled an estimate
in the envelope and nothing refuses on it (the budget layer is M1).

## Shapes

Verified: two shapes suffice for the eight use-case sources: `raw` for JSON, text and Atom, `page`
for HTML (script, style and head dropped, block tags to newlines, entities decoded, whitespace
collapsed). The fixture site's three pages reduce to their visible text. Not tested on a real
pricing page; that is the first thing the market-sweep task will show.

## Build

Verified: `CGO_ENABLED=0 go build ./cmd/tided` succeeds for darwin/arm64, linux/amd64 and
windows/amd64 (2026-11-10); the binary is 13 MB; `go vet ./...` is clean. The development machine's
toolchain is Go 1.23 with the 1.27 toolchain fetched automatically by `go.mod`.

## What the spike does not do

No daemon lifecycle beyond a `daemon` loop that ticks; no socket; no manifest file (`tided add`
writes the module's `manifest.json` directly); no budget counters; no robots or politeness; no
render tier; one path per module, so a site is one page. Each of those has its phase in
`docs/PHASES.md`.
