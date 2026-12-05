---
name: tided-grounded-research
description: Portable agent skill template showing how coding agents or local models consume fresh, bounded TIDED sources over MCP and optional Graphula formula gates.
---

# Skill Template: Grounded Research via TIDED

Attach this skill to Claude Code, Cursor, Codex, or any MCP-capable local model loop running inside
a project directory that contains a `tided.toml`.

## Tools expected (served by `tided mcp`)

1. `tided_list` — inspect every declared module with `fresh_as_of`, `changed_since`, `stale`, and `versions`.
2. `tided_grep` — search within one module under the project's daily token ceiling (`R-15`).
3. `tided_read` — read a bounded slice (`sha256`, `source`, `content_type`, `fresh_as_of`, `stale`, `truncated`).

## Procedure

1. **Check freshness before answering.** Call `tided_list`. If a required module reports
   `stale: true` or has `versions: 0`, state explicitly that stored evidence is stale or missing;
   never fabricate current facts.
2. **Read exact bounded evidence.** Use `tided_grep` to locate the relevant section, then
   `tided_read` (or read sibling paths such as `components.json` or `redirects.json` inside a
   `capture = "package"` module).
3. **Respect budget refusals.** If `tided_read` or `tided_grep` returns `refused: "tokens_per_day"`
   or `truncated: true`, stop and report the ceiling rather than guessing unseen text.
4. **Optional deterministic policy check.** Run `tided features` (or `tided gate -graph <policy>`)
   to evaluate coverage, missing parser lenses (`null` -> `unresolved`), or escalation needs
   outside model weights before relying on a capture.
5. **Cite provenance.** Include `source`, `fresh_as_of`, and `sha256` from the read envelope for
   every factual claim.
