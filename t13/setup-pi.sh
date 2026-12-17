#!/usr/bin/env bash
set -euo pipefail

if [[ $# != 1 || $1 != --build-only ]]; then
    echo 'Usage: bash setup-pi.sh --build-only' >&2
    exit 2
fi
[[ $(uname -s) == Linux ]] || { echo 'Run on Linux.' >&2; exit 2; }

cd -- "$(dirname -- "${BASH_SOURCE[0]}")"
export CGO_ENABLED=1
go test ./pc ./internal/protocol
go build -o t13-pc ./pc
