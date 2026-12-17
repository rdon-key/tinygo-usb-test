#!/usr/bin/env bash
set -euo pipefail
source "$(dirname -- "${BASH_SOURCE[0]}")/flash-test-common.sh"

if [[ ${1:-} == --test-only ]]; then shift; run_test "$@"; fi
if [[ $# -lt 3 || $1 != --flash ]]; then
    echo 'Usage: bash flash-test-ra4m1.sh --flash /dev/ttyACM<n> /path/to/bossac-1.9.1-arduino7 [host flags]'
    echo '       bash flash-test-ra4m1.sh --test-only [host flags]'
    exit 2
fi
port=$(realpath -e -- "$2") || fail 'Serial port does not exist.'
bossac=$(realpath -e -- "$3") || fail 'bossac does not exist.'
shift 3
prepare_flash "$@"
[[ $port =~ ^/dev/ttyACM[0-9]+$ && -c $port && -r $port && -w $port ]] ||
    fail "Expected a readable and writable ttyACM port, found $port."
[[ -x $bossac && $(basename -- "$bossac") == bossac-1.9.1-arduino7 ]] ||
    fail 'Specify the existing Arduino bossac-1.9.1-arduino7 executable.'
properties=$(udevadm info -q property -n "$port")
grep -Fxq ID_VENDOR_ID=2341 <<< "$properties" && grep -Fxq ID_MODEL_ID=1002 <<< "$properties" ||
    fail "Expected UNO R4 WiFi 2341:1002 on $port."
require_one_device 2341:1002

timeout 10s "$bossac" "--port=$port" -U -i ||
    fail 'Bootloader did not answer. Double-tap RESET and verify the port again.'
printf 'Writing t14-ra4m1.bin to %s\n' "$port"
timeout 60s "$bossac" "--port=$port" -U -e -w t14-ra4m1.bin -R
wait_runtime ""
run_test "$@"
