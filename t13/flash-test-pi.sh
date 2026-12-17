#!/usr/bin/env bash
set -euo pipefail

usage() {
    echo 'Usage: bash flash-test-pi.sh (--mount PATH | --test-only) [--count N] [--sudo]'
}

fail() {
    printf 'ERROR: %s\n' "$*" >&2
    exit 2
}

mode=
mountpoint=
count=1
runner=()
while (( $# )); do
    case "$1" in
        --mount)
            [[ -z $mode && -n ${2:-} ]] || fail 'Specify one BOOTSEL mountpoint.'
            mode=flash
            mountpoint=$2
            shift
            ;;
        --test-only)
            [[ -z $mode ]] || fail 'Choose either --mount or --test-only.'
            mode=test
            ;;
        --count)
            [[ ${2:-} =~ ^(0|[1-9][0-9]*)$ ]] || fail 'Count must be a nonnegative integer.'
            count=$2
            shift
            ;;
        --sudo) runner=(sudo --) ;;
        -h|--help) usage; exit 0 ;;
        *) usage >&2; fail "Unknown argument: $1" ;;
    esac
    shift
done
[[ -n $mode ]] || { usage >&2; exit 2; }
[[ $(uname -s) == Linux ]] || fail 'Run this script on the Raspberry Pi (Linux).'

# Resolve the mountpoint before moving into the bundle directory.
if [[ $mode == flash ]]; then
    mountpoint=$(realpath -e -- "$mountpoint") || fail 'The BOOTSEL mountpoint does not exist.'
fi
cd -- "$(dirname -- "${BASH_SOURCE[0]}")"
[[ -x ./t13-pc ]] || fail 'Build the host with bash setup-pi.sh --build-only first.'

if [[ $mode == flash ]]; then
    [[ -s t13-pico.uf2 ]] || fail 'Build t13-pico.uf2 first.'
    source_device=$(findmnt -rn -o SOURCE --mountpoint "$mountpoint") ||
        fail "No filesystem is mounted at $mountpoint."
    [[ -b $source_device && $(lsblk -dnro LABEL -- "$source_device") == RPI-RP2 ]] ||
        fail "The mountpoint is not on an RPI-RP2 block device: $source_device."
    [[ -r $mountpoint/INFO_UF2.TXT ]] &&
        grep -Eq '^Board-ID:[[:space:]]*RPI-RP2[[:space:]]*$' "$mountpoint/INFO_UF2.TXT" ||
        fail "The BOOTSEL volume at $mountpoint did not identify itself as RPI-RP2."
    boot_devices=$(lsusb -d 2e8a:0003) || fail 'The RP2040 BOOTSEL USB device is not enumerated.'
    [[ -n $boot_devices && $boot_devices != *$'\n'* ]] || fail 'Connect exactly one RP2040 BOOTSEL device.'
    if lsusb -d cafe:5a13; then
        fail 'A T13 device is already enumerated. Disconnect it before flashing.'
    fi

    printf 'Writing %s to %s (%s)\n' t13-pico.uf2 "$mountpoint" "$source_device"
    timeout 20s cp -- t13-pico.uf2 "$mountpoint/t13-pico.uf2"
    if findmnt -rn --mountpoint "$mountpoint" >/dev/null; then
        timeout 20s sync -f "$mountpoint" ||
            ! findmnt -rn --mountpoint "$mountpoint" >/dev/null ||
            fail 'Could not flush the UF2 while the BOOTSEL volume was mounted.'
    fi

    # BOOTSEL disappearing and runtime USB enumeration are separate events.
    for ((attempt=0; attempt<30; attempt++)); do
        if ! findmnt -rn --mountpoint "$mountpoint" >/dev/null &&
            lsusb -d cafe:5a13 >/dev/null; then
            break
        fi
        sleep 1
    done
    (( attempt < 30 )) || fail 'Timed out waiting for BOOTSEL to unmount and T13 USB to enumerate.'
fi

lsusb -d cafe:5a13 || fail 'T13 USB device cafe:5a13 is not enumerated.'
exec "${runner[@]}" ./t13-pc -count "$count" -out "$PWD/results"
