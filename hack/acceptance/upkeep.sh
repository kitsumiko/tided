#!/bin/sh
# Bounded local bridge acceptance. This does not satisfy the M2 isolation gate.
set -eu
cd "$(dirname "$0")/../.."
go test -race -count=1 ./internal/upkeep
echo "Reference upkeep: met"
