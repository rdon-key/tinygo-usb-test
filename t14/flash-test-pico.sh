#!/usr/bin/env bash
set -euo pipefail
source "$(dirname -- "${BASH_SOURCE[0]}")/flash-test-common.sh"
flash_uf2 RPI-RP2 2e8a:0003 t14-pico.uf2 "$@"
