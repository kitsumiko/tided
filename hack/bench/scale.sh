#!/bin/sh
# Reproducible local single-host scale benchmark for TIDED (DR-010).
# Usage: sh hack/bench/scale.sh [urls] [origins] [concurrency]
set -eu
ROOT="$(CDPATH= cd -- "$(dirname -- "$0")/../.." && pwd)"
cd "$ROOT"

URLS="${1:-1000}"
ORIGINS="${2:-25}"
CONC="${3:-64}"

TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT

CGO_ENABLED=0 go build -o "$TMP/tided" ./cmd/tided
go run hack/bench/scale_harness.go -bin "$TMP/tided" -urls "$URLS" -origins "$ORIGINS" -concurrency "$CONC"
