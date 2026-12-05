# Decoupled Formula Policy Gates (`tided features`, `tided gate`)

> Status: design specification and M2.7 implementation slice (`tided.policy-features/v1`).
> Follows [DR-001](../decisions/DR-001-independent-and-clean-room.md) (clean-room engineering from
> public specifications), [DR-002](../decisions/DR-002-go-daemon-and-worker-boundary.md)
> (`CGO_ENABLED=0` static Go binary, isolated subprocesses),
> [DR-003](../decisions/DR-003-open-source-scope-and-contracts.md) (zero verdicts or domain
> classifiers in open core), and
> [DR-006](../decisions/DR-006-structural-capture-and-policy-export.md) (decoupled formula-gate
> export with honest `null` missingness).

## 1. Problem and Goal

TIDED observes web sources and stores deterministic, content-addressed artifacts (`raw.html`,
`components.json`, `redirects.json`, `screenshot.png`, `index`, and `state.json`). Operators and
external orchestrators frequently need to evaluate deterministic policies over those captures — for
example:

- **Tier escalation gating:** decide when an HTTP snapshot appears to be a thin client-rendered
  shell (`raw_bytes` / `components_emitted` low, `scripts_count` high) that merits headless browser
  rendering (`driver = "chrome"` or an external driver).
- **Coverage & freshness gating:** hold captures whose `coverage_status` is `partial` (budget
  exhausted) or `stale = "true"` instead of silently feeding truncated facts to an agent.
- **Policy revision drift auditing:** compare two policy graphs (`-compare`) across all stored
  modules before rolling out a threshold change.

TIDED keeps itself strictly an **observer**, never a verdict engine. Instead of embedding custom
rule interpreters or hard-coded heuristics inside `tided`, this slice exposes:

1. **`tided features`** — pure stdlib JSONL exporter transforming stored module artifacts and
   freshness state into deterministic, graph-ready feature rows (`id`, `circumstances`, `params`)
   with exact integer strings and explicit JSON `null` for unobserved dimensions.
2. **`tided gate`** — optional, fail-closed CLI subprocess bridge invoking an operator-installed
   external `graphula` binary (`graphula batch <graph.json> --input - --json`) inside the same
   isolated subprocess boundary as `tided fetch-worker`.

## 2. Public Contract Basis

- `graphula/v1` formula graph JSON IR and `graphula batch` JSONL input contract:
  <https://github.com/VeronAImars/graphula> (Apache-2.0).
- `tided.page-components/v1` coverage states (`complete`, `partial`, `unsupported`, `unavailable`,
  `not_requested`): [page-components.md](page-components.md).
- `tided.capture-package/v1` and `tided.redirect-trace/v1`:
  [crawler-core-modes.md](crawler-core-modes.md).

## 3. Canonical Feature Row Schema (`tided.policy-features/v1`)

Each stored module emits one compact JSON object per line (JSONL), ordered deterministically by
`<project>/<module>`:

```json
{"id":"demo/landing","circumstances":{"capture":"package","coverage_status":"complete","driver":"http","has_changed":"false","has_errors":"false","redirect_trace_captured":"true","representation":"http_html","screenshot_captured":"false","shape":"components","stale":"false"},"params":{"components_emitted":"18","controls_count":"1","error_count":"0","frames_count":"0","http_status":"200","inferred_nodes":"0","js_redirect_indicator_count":"0","links_count":"4","media_count":"1","meta_refresh_count":"0","parse_repairs":"0","raw_bytes":"1420","redirect_hops":"2","script_syntax_hits":"1","scripts_count":"2","tables_count":"1","text_runs_count":"14","versions":"1"}}
```

### 3.1 Honest Missingness Invariant (Missing ≠ Zero)

Every numeric parameter is serialized either as an **exact decimal integer string** (for example
`"42"`, never raw floating-point JSON numbers) or as **JSON `null`** when that dimension was not
observed:

- If a module has no stored version yet, all content-derived params (`http_status`, `raw_bytes`,
  structural counts, redirect counts) are `null`.
- If a module was not parsed by `internal/pagecomp` (`coverage_status = "unparsed"`) or its payload
  was non-HTML / unsupported (`coverage_status = "unsupported"` or `"unavailable"`), every
  structural parameter is `null`.
- If a `shape = "components"` or `capture = "package"` module disabled a parser lens via
  `parsers = [...]` (so `doc.Coverage.<dimension> == "not_requested"` or `tables` was disabled),
  that dimension's parameter is `null` — never `"0"`.
- If `tools = ["redirect_trace"]` was not enabled (`redirect_trace_captured = "false"`),
  `redirect_hops`, `meta_refresh_count`, and `js_redirect_indicator_count` are `null` — never `"0"`.

This invariant maps directly to 3-valued policy evaluation (`determined` / `unresolved` /
`outside_scope`): a downstream formula checking `param_missing` sees `unresolved` when a lens was
switched off instead of silently misreading an off lens as zero.

### 3.2 Canonical Circumstances

| Circumstance | Values | Source |
|---|---|---|
| `shape` | `page`, `pages`, `raw`, `feed`, `json`, `links`, `components`, `folder`, `news` | `manifest.json` |
| `capture` | `snapshot`, `package`, `screenshot` | `manifest.json` (default `snapshot`) |
| `driver` | `http`, `chrome`, or external slug | `index` manifest if present, else module config |
| `representation` | `http_html`, `rendered_dom`, `raw_html`, `none` | `components.json` / `index` manifest |
| `coverage_status` | `complete`, `partial`, `unsupported`, `unavailable`, `unparsed` | `components.json` coverage |
| `redirect_trace_captured` | `true`, `false` | presence of `redirects.json` in latest version |
| `screenshot_captured` | `true`, `false` | presence of `screenshot.png` in latest version |
| `stale` | `true`, `false` | `store.Stale(module, state)` |
| `has_errors` | `true`, `false` | `len(state.Errors) > 0` |
| `has_changed` | `true`, `false` | `!state.ChangedSince.IsZero()` |

### 3.3 Canonical Params

| Param | Type when observed | `null` when |
|---|---|---|
| `versions` | exact integer string | never (`"0"` before first version) |
| `error_count` | exact integer string | never (`"0"` when healthy) |
| `http_status` | exact integer string | not recorded (no `package` index or `redirects.json`) |
| `raw_bytes` | exact integer string | no stored version yet |
| `components_emitted` | exact integer string | `coverage_status` not `complete`/`partial` |
| `inferred_nodes` | exact integer string | `coverage_status` not `complete`/`partial` |
| `parse_repairs` | exact integer string | `coverage_status` not `complete`/`partial` |
| `text_runs_count` | exact integer string | `coverage.text_runs` not `complete`/`partial` |
| `links_count` | exact integer string | `coverage.links` not `complete`/`partial` |
| `controls_count` | exact integer string | `coverage.controls` not `complete`/`partial` |
| `frames_count` | exact integer string | `coverage.frames` not `complete`/`partial` |
| `scripts_count` | exact integer string | `coverage.scripts` not `complete`/`partial` |
| `script_syntax_hits` | exact integer string | `coverage.script_syntax` not `complete`/`partial` |
| `tables_count` | exact integer string | `extractor.modules.tables` false or unparsed |
| `media_count` | exact integer string | `coverage.media` not `complete`/`partial` |
| `redirect_hops` | exact integer string | `redirects.json` absent |
| `meta_refresh_count` | exact integer string | `redirects.json` absent |
| `js_redirect_indicator_count` | exact integer string | `redirects.json` absent |

## 4. Schema-Aware Projection (`-graph <path>`)

`graphula batch` strictly validates that every key present in a JSONL row's `circumstances` and
`params` objects is declared by the target `<graph.json>` (rejecting undeclared extra keys).
Because individual policy graphs typically declare only the subset of signals they care about (for
example 4 parameters and 2 circumstances), `tided features -graph <path>` and
`tided gate -graph <path>` read the target graph's declared `params[].name` and
`circumstances[].name` lists using standard Go `encoding/json` (zero Graphula code imported) and
project each row strictly to those declared keys:

- Declared `params` keys present in TIDED's canonical map carry their exact string value or `null`.
- Declared `params` keys unknown to TIDED are emitted as `null` (so missingness stays explicit
  rather than falling back silently to a graph default).
- Declared `circumstances` keys present in TIDED's canonical map are emitted verbatim so unexpected
  circumstance values still fail closed inside the evaluator.

When `-compare <graph_b.json>` is supplied to `tided gate`, projection uses the intersection of
declared keys accepted by both graphs (failing closed if a graph cannot be read or is not valid
`graphula/v1` JSON).

## 5. Isolated Subprocess Execution (`tided gate`)

`tided gate` locates the external `graphula` binary strictly through explicit operator control:

1. `-bin <path>` flag if provided.
2. `$TIDED_GRAPHULA_BIN` environment variable if set (setting `TIDED_GRAPHULA_BIN=none` forces
   explicit fail-closed absence for testing).
3. `exec.LookPath("graphula")` on `PATH`.

When absent or non-executable, `tided gate` fails closed with:

```text
errored: graphula binary not installed
```

When present, `tided gate` invokes:

```sh
<graphula-bin> batch <abs-graph-path> --input - [--compare <abs-compare-path>] [--output <id>]... [--drifted-only] --json
```

under the same subprocess isolation guarantees as `tided fetch-worker`:

- **Working directory:** fresh empty temporary directory (`os.MkdirTemp`), removed on exit.
- **Environment:** minimal allowlist (`PATH`, `TMPDIR`, `TEMP`, `TMP`, `SYSTEMROOT`, `WINDIR`).
  `$TIDED_HOME`, `$HOME`, store paths, and credentials are withheld.
- **Resource bounds:** `stdin` streams the projected JSONL rows; `stdout` is capped at 4 MiB;
  `stderr` is capped at 4 KiB; execution is bounded by a 30-second context timeout.

## 6. CLI Surface

```sh
# Export full canonical JSONL feature rows for the current project (or -project P, -module M)
tided features [-project P] [-module M] [-graph PATH]

# Evaluate stored modules through an operator-installed graphula binary
tided gate -graph PATH [-compare PATH] [-output ID]... [-drifted-only] [-project P] [-module M] [-bin PATH]
```

## 7. Clean-Room Reference Policy Pack (`examples/policy-gate/`)

`examples/policy-gate/escalation.graphula.json` provides a synthetic, domain-agnostic `graphula/v1`
capture-escalation policy demonstrating 3-valued gating over TIDED features:

- `coverage_status == "unsupported"` or `"unparsed"` → `outside_scope` ("non-HTML or unparsed capture")
- `stale == "true"` or `has_errors == "true"` → `hold_stale`
- `coverage_status == "partial"` → `hold_partial`
- `scripts_count` or `components_emitted` missing (`null`, e.g. parser lens off) → `unresolved`
- `representation == "http_html"` with `scripts_count >= 1` and `components_emitted < 12` → `escalate_render`
- otherwise → `stay_http`

## 8. Acceptance Criteria (M2.7)

Verified offline by `hack/acceptance/formula_gates.sh` and `go test -race ./...`:

1. `tided sync -once` captures fixture modules covering (a) a rich HTML `capture = "package"` with
   `tools = ["redirect_trace"]`, (b) a thin JS shell HTML page with `shape = "components"`, (c) a
   filtered-lens module (`parsers = ["text", "tables"]` with `scripts` disabled), and (d) a
   non-HTML JSON endpoint (`coverage_status = "unsupported"`).
2. `tided features` exports deterministic JSONL rows verifying exact string-encoded integers and
   JSON `null` for `scripts_count` when `scripts` is `not_requested`, `redirect_hops` when
   `redirect_trace` is off, and all structural counts when `coverage_status = "unsupported"`.
3. `tided features -graph examples/policy-gate/escalation.graphula.json` projects rows strictly to
   the graph's declared inputs while preserving JSON `null` on unobserved params.
4. `tided gate` fails closed with `errored: graphula binary not installed` under
   `TIDED_GRAPHULA_BIN=none`.
5. `tided gate` executes inside a stripped-environment temp-workdir sandbox (withholding
   `$TIDED_HOME`), passing projected JSONL over `stdin` and returning valid `graphula/v1` JSON
   output (verified both with a self-contained offline fixture stub and, when `$TIDED_GRAPHULA_BIN`
   points to a compiled `graphula` binary, directly against real `graphula`).
