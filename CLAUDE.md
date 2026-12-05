# TIDED

Personal project of **veronaimars** (maintainer). Pushes over the `github-veronaimars` SSH alias
and no other identity. Private repository, no licence until public (Apache-2.0 then, DR-003).
House commit and PR grammar applies: Conventional Commits, one thing per commit, `git commit -s`,
explicit-path staging, no co-author trailer. `hack/check.sh` must be clean before every commit (it includes the brand rule: the name is TIDED in
prose, lowercase only for the command, file names, module path, slug and domain; `brand/README.md`).

Independent and clean-room (DR-001): everything here is written here from public sources with a
URL per claim or from TIDED's own fetches. No code, data or infrastructure from any other
organisation. No partner, sponsor or employer is named anywhere in this repository; people are
handles.

Start with `README.md`, then `docs/DESIGN.md`, `docs/REQUIREMENTS.md`, `ROADMAP.md` and
`docs/PHASES.md`. The YAML block in PHASES is the ledger; `hack/acceptance/phases.json` maps each
gate to the script that proves it. A phase cites the design sections it rests on; a phase with no
section behind it is not a phase yet. A significant subsystem gets a document in `docs/design/`
before its code lands. Decisions are records in `docs/decisions/`, numbered once, never renumbered.
Every fact in a document is marked verified (how, when), reported (by whom) or inferred (from what).
Long-form context lives in the maintainer's private notes, not here.
