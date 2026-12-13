#!/usr/bin/env bash
set -euo pipefail
arch=${1:-$(go env GOARCH)}
out=$(realpath -m "${2:?supply target architecture and output path}")
cd "$(dirname "$0")/../guest/systemd-compat"
GOOS=linux GOARCH="$arch" CGO_ENABLED=0 go build -mod=readonly -trimpath -buildvcs=false -o "$out" .
