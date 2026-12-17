#!/usr/bin/env bash
set -euo pipefail
cd -- "$(dirname -- "${BASH_SOURCE[0]}")"

if [[ $# != 1 || $1 != --build-only ]]; then
    echo 'Usage: bash setup-pi.sh --build-only'
    exit 2
fi
[[ $(uname -s) == Linux ]] || { echo 'Run on Linux.' >&2; exit 2; }

if ! command -v go >/dev/null && [[ -x /usr/local/go/bin/go ]]; then
    export PATH="/usr/local/go/bin:$PATH"
fi

log=$(mktemp ./host-build-XXXXXXXX.log)
echo "Host build log $log"
{
    sha256sum -c SHA256SUMS
    uname -srm
    go version
    pkg-config --modversion libusb-1.0
    cc --version | sed -n '1p'
    bash -n setup-pi.sh
    for script in flash-test-*.sh; do bash -n "$script"; done
    go env GOOS GOARCH CGO_ENABLED
    CGO_ENABLED=1 go build -trimpath -o t14-pc ./pc
    ./t14-pc -version
    sha256sum t14-pc > SHA256SUMS.host
    cat SHA256SUMS.host
} 2>&1 | tee "$log"
