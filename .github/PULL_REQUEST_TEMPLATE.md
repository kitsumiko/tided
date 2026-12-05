## Summary

- What changed and why (one concise bullet per logical change).

## Gate

- Command run: `sh hack/ci.sh`
- Result: `PASS` / `Not run (why)`
- Exact measurements / test coverage table (every number backed by a command run this session):

| Check | Measures | Result |
|---|---|---|
| `sh hack/check.sh` | Scrub and brand rule | |
| `go test -race ./...` | Unit and integration tests | |
| `CGO_ENABLED=0` 3-OS build | `darwin/arm64`, `linux/amd64`, `windows/amd64` | |
| `hack/acceptance/` gates | `phases.json` acceptance scripts | |

## Merge preconditions

- Base branch up to date, DCO sign-off on all commits, no `.github/workflows/`.

## Review

- Independent review status (or `Not yet reviewed`).

## Ledger

- `docs/PHASES.md` and `hack/acceptance/phases.json` rows updated (or `No phase transition`).

## Checklist

- [ ] Conventional Commits (`git commit -s`), explicit staging, no attribution trailers
- [ ] `sh hack/check.sh` clean (no private terms, TIDED brand rule)
- [ ] DR-001 clean-room rule upheld (no partner, sponsor, or employer names)
- [ ] Claims marked verified, reported, or inferred
