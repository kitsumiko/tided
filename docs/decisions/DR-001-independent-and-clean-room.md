# DR-001 — Independent and clean-room

**Date:** 2026-10-31. **Status:** decided. **Maintainer:** veronaimars.

## Question

Where does TIDED's data come from on day one, and what may the codebase draw on?

## Context

- The landscape study treated this as a greenfield project with a cold-start problem: no
  corpus, no fetch history, and therefore no flywheel until the daemon has run for a while.
- TIDED's product is a daemon on the user's machine that keeps that user's own sources
  current. The corpus that matters is the one each install builds for itself.

## Decision

TIDED is independent and clean-room.

- Everything in this repo is written here, from public sources with a URL per claim, or from
  TIDED's own fetches.
- No outside corpus, dataset, scrape store or categorization history is imported or synced in.
  If a third-party dataset is ever added, it arrives with its license recorded in a decision
  record first.
- No code, data or infrastructure from any other organisation.
- The cold start is accepted. Each install's corpus starts empty and fills from the manifest
  the user checks in.

## Consequences

- The cold-start risk stays and is answered by the product shape: hourly fetches of a small
  manifest produce a useful history within a day.
- Any external module or dataset adopted later is built from TIDED's own fetches of public
  sources, or included under a recorded licence in its own decision record.
- The landscape study's "nobody re-crawls" gap is served by the product, not by a seeded
  archive.
