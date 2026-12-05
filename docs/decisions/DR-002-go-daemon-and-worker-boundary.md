# DR-002 — Go static binary, bounded worker boundary, and platform tiers

**Date:** 2026-10-31 (scoped to open keeper repository 2026-12-03). **Status:** decided. **Maintainer:** veronaimars.

## Question

What language, process boundary, and platform-tier shape does the open-source TIDED keeper take?

## Context

- TIDED's core daemon is I/O-bound: scheduled HTTP/feed/folder fetches, content-addressed version
  storage, budget accounting, and MCP stdio serving over a local Unix socket.
- The highest-risk step in acquisition is parsing untrusted HTML and invoking headless browser
  renders, which must never share memory or store access with the keeper daemon.
- Cross-compiling a single zero-cgo binary keeps distribution, local verification (`sh hack/ci.sh`),
  Homebrew cask packaging, and notarization simple for a small maintainer team.
- Any external UI or client speaks to the keeper over its documented local CLI JSON, socket, and
  MCP interfaces rather than embedding a second engine.

## Options and the cost of being wrong

1. **Single static Go binary (`CGO_ENABLED=0`).** Cross-compiles cleanly to macOS, Linux, and
   Windows with zero cgo; full HTTP/TLS/JSON kit in the Go standard library plus the official Go
   MCP SDK (`github.com/modelcontextprotocol/go-sdk`). Wrong only if a hot parsing or diffing path
   proves CPU-bound under real measurements.
2. **Native C++ engine in-process.** Higher memory-safety risk when parsing hostile HTML inside the
   main daemon process and heavier cross-platform build/release machinery.
3. **Go default with bounded external tools/workers.** Go for the keeper CLI, daemon, store, and
   MCP server; isolated child processes (`tided fetch-worker`) for acquisition; native tools (C++ or
   Rust) permitted only when justified by a measurement, strictly behind a process or C ABI
   boundary and never as a build dependency of the keeper daemon.

## Decision

Option 3, with Option 1 as the default for every component in `tided-io/tided`:

- **Daemon, CLI, store, and MCP server: Go.** One Go module (`github.com/tided-io/tided`), one
  static `CGO_ENABLED=0` binary.
- **Isolated acquisition boundary:** Standard HTTP and headless browser fetches run in short-lived
  `tided fetch-worker` child processes with a stripped environment, temp working directory, and
  bounded pipes (`docs/design/pluggable-drivers.md`).
- **Bounded native extensions (optional):** Any future C++ or Rust extractor or driver runs as a
  separate process (or external `fetch-worker` binary) and is never required to compile `tided`.
- **Platform tiers:**
  - **macOS (`darwin/arm64`):** tier 1 for CLI, daemon, and MCP (Homebrew cask, signed and
    notarized in M3).
  - **Linux (`linux/amd64`):** tier 1 for CLI, daemon, and MCP.
  - **Windows (`windows/amd64`):** tier 2 — cross-compiled in `sh hack/ci.sh` from the same
    sources, best-effort, HTTP fetching only until headless rendering is verified there.

## Consequences

- `sh hack/ci.sh` enforces three-target `CGO_ENABLED=0` builds (`darwin/arm64`, `linux/amd64`,
  `windows/amd64`) before any change merges (R-26).
- Optional rendered fetching (`render = true`) uses an existing Chrome/Chromium binary on the host
  and fails closed (`errored: no browser`) when absent; `tided` never bundles a browser runtime.
- External UI clients, agent harnesses, and custom fetch drivers remain completely decoupled from
  the Go binary and interact strictly through documented wire contracts ([DR-003](DR-003-open-source-scope-and-contracts.md)).
