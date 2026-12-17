#!/usr/bin/env bash
set -euo pipefail
source "$(dirname -- "${BASH_SOURCE[0]}")/flash-test-common.sh"
flash_uf2 RP2350 2e8a:000f t14-pico2.uf2 "$@"
