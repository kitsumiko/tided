# DR-006 — Structural extraction, modular capture modes, and decoupled formula-gate export

**Date:** 2026-12-04. **Status:** decided. **Maintainer:** veronaimars.

## Question

Should HTML5 structural page-component extraction (`shape = "components"`, `tided parse`),
modular capture modes (`driver`, `render_wait`, `capture`, `tools`), and decoupled formula-gate
export (`tided features`, `tided gate`) live in open-source `tided-io/tided`, and what boundary
keeps TIDED decoupled from downstream policy evaluators and classifiers?

## Context

- Under [DR-003](DR-003-open-source-scope-and-contracts.md), `tided-io/tided` ships a complete local
  keeper substrate that observes sources, stores content-addressed snapshots with provenance, and
  serves exact bounded reads over CLI and MCP — never verdicts, rankings, or domain judgments.
- Plain boilerplate-stripped text (`shape = "page"`) discards structural context needed by local
  workflows: tables whose values split across inline spans, headings and figure captions, forms and
  form-less controls, frame boundaries, inline data blocks, redirect chains, and viewport
  screenshots.
- Downstream operators increasingly want deterministic, auditable policy rules — for example,
  deciding whether an HTTP capture looks like an empty JS shell that warrants browser rendering,
  holding partial captures instead of accepting truncated counts, or comparing two policy revisions
  across stored modules — without hard-coding fragile heuristics inside TIDED or compiling an
  external rule engine into TIDED's Go binary ([DR-002](DR-002-go-daemon-and-worker-boundary.md)).
- The public Apache-2.0 `graphula/v1` specification (<https://github.com/VeronAImars/graphula>)
  defines a pure, exact-rational, 3-valued (`determined` / `unresolved` / `outside_scope`) formula
  graph format and JSONL batch interface where unobserved parameters are encoded explicitly as JSON
  `null` rather than zero.

## Options

1. **Keep structural extraction and capture bundles external.**
   - *Cost of being wrong:* every open-source user, agent harness, and verification pipeline must
     re-implement HTML5 span alignment, control redaction, redirect-cookie scrubbing, and atomic
     package storage, fragmenting the open substrate.
2. **Embed a rule engine or built-in domain classifier inside `tided`.**
   - *Cost of being wrong:* violates [DR-002](DR-002-go-daemon-and-worker-boundary.md) (bloat or
     CGO/runtime coupling) and [DR-003](DR-003-open-source-scope-and-contracts.md) (TIDED reports
     observed content and measurements; it does not emit verdicts or own domain taxonomy).
3. **Keep pure structural observation, modular capture, and honest feature export in open core;
   invoke external formula evaluators strictly over a decoupled JSONL subprocess boundary.**
   - *Cost of being wrong:* low; the exported JSONL rows are plain stdlib JSON usable by any
     downstream evaluator (`graphula`, `jq`, Python, or a custom CLI), and `tided gate` stays
     strictly optional.

## Decision

Choose **Option 3**:

1. **Structural HTML5 extraction (`M2.5`, `docs/design/page-components.md`) belongs in open core.**
   - `internal/pagecomp`, `shape = "components"`, `parsers = [...]`, and offline `tided parse`
     emit deterministic `tided.page-components/v1` JSON built clean-room from WHATWG HTML, WAI-ARIA
     1.2, and RFC 3986 ([DR-001](DR-001-independent-and-clean-room.md)).
   - Extracted output records observed structure, half-open byte spans, mandatory control value
     redaction, explicit frame gaps, non-executing static JS lexical facts, and per-dimension
     `coverage` (`complete`, `partial`, `unsupported`, `unavailable`, `not_requested`). Never
     verdicts or trusted role claims.
2. **Modular crawler core modes (`M2.6`, `docs/design/crawler-core-modes.md`) belong in open core.**
   - Every HTTP(S) module can independently configure `driver` (`http`, `chrome`, or strict
     operator-installed external slug), bounded `render_wait` (`0s`..`60s`), `capture` (`snapshot`,
     `package`, `screenshot`), and opt-in `tools` (`redirect_trace`, `screenshot`) over the
     isolated `tided fetch-worker` JSON protocol (`docs/design/pluggable-drivers.md`).
   - `redirect_trace` persists sorted cookie names only (`set_cookie_names`), stripping all cookie
     values and never executing JavaScript.
3. **Decoupled formula-gate export and optional runner (`M2.7`, `docs/design/formula-policy-gates.md`)
   belong in open core with zero compile-time policy dependency.**
   - `tided features` exports deterministic JSONL feature rows (`id`, `circumstances`, exact
     string-encoded integer `params`) from stored modules.
   - **Honest missingness invariant:** any dimension whose coverage is `not_requested`,
     `unsupported`, or `unavailable`, or whose opt-in tool (such as `redirect_trace`) was not run,
     MUST export as JSON `null` — never `"0"` — so downstream 3-valued evaluators never mistake an
     unobserved lens for a zero count.
   - `tided features -graph <path>` and `tided gate -graph <path>` project each exported row's keys
     to the `params` and `circumstances` declared in `<path>` (retaining JSON `null` for unobserved
     declared parameters) so focused `graphula/v1` graphs evaluate stored captures cleanly without
     glue scripts.
   - `tided gate` is a pure optional CLI subprocess bridge to an operator-installed `graphula`
     binary (`-bin`, `$TIDED_GRAPHULA_BIN`, or `graphula` on `PATH`), running inside the same
     stripped-environment, temporary-workdir, bounded-pipe sandbox as `tided fetch-worker` and
     failing closed (`errored: graphula binary not installed`) when absent.
4. **Zero policy lock-in or verdicts in `tided-io/tided`.**
   - `tided` ships only a clean-room synthetic reference example (`examples/policy-gate/`).
     Domain-specific policy packs, classifiers, and external UI builders live outside this
     repository and attach strictly over TIDED's open schemas.

## Consequences

- `tided-io/tided` remains a single `CGO_ENABLED=0` static Go binary with zero external runtime
  dependencies beyond the user's own sources and optional operator-installed drivers or evaluators.
- `tided sync`, `tided fetch`, `tided read`, `tided mcp`, `tided parse`, and `tided features` work
  identically whether or not `graphula` is installed.
- Downstream policy graphs can distinguish `complete`, `partial`, `unsupported`, and unobserved
  (`null` → `unresolved`) captures mathematically instead of conflating missing lenses with zero.
- Phase ledger (`docs/PHASES.md`), requirements (`docs/REQUIREMENTS.md` R-42..R-46), and acceptance
  gates (`hack/acceptance/phases.json`) track `M2.5`, `M2.6`, and `M2.7` as explicit end-to-end
  slices.
