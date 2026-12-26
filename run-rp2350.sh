#!/usr/bin/env bash
set -uo pipefail
source "$(dirname -- "${BASH_SOURCE[0]}")/run-mcu-common.sh"
batch_mcu=rp2350
batch_main "$@"
