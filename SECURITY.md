# Security Policy

## Reporting a vulnerability

TIDED is currently a private pre-release repository maintained by `@veronaimars`.

If you discover a security issue — including process-isolation escapes, SSRF/redirect bypasses, `robots.txt` bypasses, path traversal in the store, or budget-enforcement bypasses — please report it privately to the maintainer rather than posting exploit details in public channels.

## Security boundaries enforced by design

- **No agent shell in the keeper:** TIDED serves bounded read-only views over stored content and never executes fetched content as instructions or commands (`docs/DESIGN.md` §2).
- **No root privileges:** The daemon and CLI operate strictly within the user's own session and store (`$TIDED_HOME` or user application-support path; R-27).
- **Binary payload withholding:** Binary modules (PDFs, archives, images, invalid UTF-8) are returned as metadata envelopes (`binary: true`, `sha256`, `bytes`, `content_type`) rather than raw text dumps.
- **Explicit fetch ceilings and politeness:** HTTP fetches enforce `robots.txt`, redirect limits, `https`-to-`http` downgrade refusal, per-origin rate limits, and `bytes_per_fetch` ceilings.
