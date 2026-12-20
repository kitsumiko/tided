#!/bin/sh
set -eu
cd "$(dirname "$0")/../.."
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
go test -count=1 ./internal/news ./internal/store ./internal/manifest ./cmd/tided
CGO_ENABLED=0 go build -o "$work/tided" ./cmd/tided
TIDED_ALLOW_LOOPBACK=1 python3 hack/acceptance/news.py "$work/tided"
echo "M2.4: met"
