#!/usr/bin/env bash

bundle_dir=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)

fail() {
    printf 'ERROR %s\n' "$*" >&2
    exit 2
}

require_one_device() {
    local listing
    listing=$(lsusb -d "$1") || fail "USB device $1 did not enumerate."
    [[ -n $listing && $listing != *$'\n'* ]] || fail "Expected exactly one USB device with ID $1."
    printf '%s\n' "$listing"
}

prepare_flash() {
    [[ $(uname -s) == Linux && $EUID != 0 ]] || fail 'Write firmware as the ordinary Pi test user.'
    cd -- "$bundle_dir"
    [[ -x ./t14-pc ]] || fail 'Run bash setup-pi.sh --build-only first.'
    ./t14-pc -check-args "$@"
    sha256sum -c SHA256SUMS
    if lsusb -d cafe:5a14; then
        fail 'Disconnect the existing T14 device before writing firmware.'
    fi
}

wait_runtime() {
    local mountpoint=$1 attempt
    for ((attempt=0; attempt<30; attempt++)); do
        if { [[ -z $mountpoint ]] || ! findmnt -rn --mountpoint "$mountpoint" >/dev/null; } &&
            lsusb -d cafe:5a14 >/dev/null; then
            require_one_device cafe:5a14
            return
        fi
        sleep 1
    done
    fail 'Timed out waiting for the T14 runtime device.'
}

run_test() {
    cd -- "$bundle_dir"
    [[ -x ./t14-pc ]] || fail 'Run bash setup-pi.sh --build-only first.'
    if [[ ${T14_SUDO:-0} == 1 ]]; then
        mkdir -p results
        exec sudo -n -- ./t14-pc "$@"
    fi
    exec ./t14-pc "$@"
}

flash_uf2() {
    local board=$1 boot_id=$2 firmware=$3 mountpoint source_device
    shift 3
    if [[ ${1:-} == --test-only ]]; then shift; run_test "$@"; fi
    if [[ $# -lt 2 || $1 != --mount ]]; then
        echo "Usage: bash $(basename -- "$0") --mount /path/to/$board [host flags]"
        echo "       bash $(basename -- "$0") --test-only [host flags]"
        exit 2
    fi

    mountpoint=$(realpath -e -- "$2") || fail 'BOOTSEL mountpoint does not exist.'
    shift 2
    prepare_flash "$@"
    source_device=$(findmnt -rn -o SOURCE --mountpoint "$mountpoint") ||
        fail "No filesystem is mounted at $mountpoint."
    [[ -b $source_device && $(lsblk -dnro LABEL -- "$source_device") == "$board" ]] ||
        fail "Expected a $board block device at $mountpoint."
    [[ -r $mountpoint/INFO_UF2.TXT ]] &&
        grep -Eq "^Board-ID:[[:space:]]*$board[[:space:]]*$" "$mountpoint/INFO_UF2.TXT" ||
        fail "Unexpected INFO_UF2.TXT at $mountpoint."
    require_one_device "$boot_id"

    printf 'Writing %s to %s (%s)\n' "$firmware" "$mountpoint" "$source_device"
    timeout 20s cp -- "$firmware" "$mountpoint/$firmware"
    if findmnt -rn --mountpoint "$mountpoint" >/dev/null; then
        timeout 20s sync -f "$mountpoint" ||
            ! findmnt -rn --mountpoint "$mountpoint" >/dev/null ||
            fail 'Could not flush the UF2 while BOOTSEL was mounted.'
    fi
    wait_runtime "$mountpoint"
    run_test "$@"
}
