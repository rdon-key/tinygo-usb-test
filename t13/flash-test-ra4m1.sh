#!/usr/bin/env bash
set -euo pipefail

usage() {
    echo 'Usage: bash flash-test-ra4m1.sh (--check | --flash) --port PATH --bossac PATH [--count N] [--sudo]'
}

fail() {
    printf 'ERROR: %s\n' "$*" >&2
    exit 2
}

mode=
port=
bossac=
count=1
runner=()
while (( $# )); do
    case "$1" in
        --check|--flash)
            [[ -z $mode ]] || fail 'Choose either --check or --flash.'
            mode=$1
            ;;
        --port)
            [[ -n ${2:-} ]] || fail 'Specify the bootloader serial port.'
            port=$2
            shift
            ;;
        --bossac)
            [[ -n ${2:-} ]] || fail 'Specify the Arduino bossac executable.'
            bossac=$2
            shift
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
[[ -n $mode && -n $port && -n $bossac ]] || { usage >&2; exit 2; }
[[ $(uname -s) == Linux && $EUID != 0 ]] || fail 'Run as the test user on the Raspberry Pi.'
port=$(realpath -e -- "$port") || fail 'The specified serial port does not exist.'
bossac=$(realpath -e -- "$bossac") || fail 'The specified bossac does not exist.'
[[ -f $bossac && -x $bossac ]] || fail 'Specify an executable Arduino bossac.'
[[ $port =~ ^/dev/ttyACM[0-9]+$ && -c $port ]] || fail "Expected a ttyACM device: $port."
[[ -r $port && -w $port ]] || fail "Cannot read/write $port. Check dialout membership."

properties=$(udevadm info -q property -n "$port")
grep -Fxq ID_VENDOR_ID=2341 <<< "$properties" &&
    grep -Fxq ID_MODEL_ID=1002 <<< "$properties" ||
    fail "Expected UNO R4 WiFi 2341:1002 on $port. Double-tap RESET, then check the port again."
boot_devices=$(lsusb -d 2341:1002) || fail 'The UNO R4 WiFi is not enumerated.'
[[ -n $boot_devices && $boot_devices != *$'\n'* ]] || fail 'Connect exactly one UNO R4 WiFi bootloader device.'
if lsusb -d cafe:5a13; then
    fail 'Disconnect the existing T13 device before flashing the UNO R4 WiFi.'
fi

cd -- "$(dirname -- "${BASH_SOURCE[0]}")"
firmware=t13-ra4m1.bin
[[ -x ./t13-pc ]] || fail 'Build the host with bash setup-pi.sh --build-only first.'
[[ -s $firmware ]] || fail "Missing firmware: $firmware."

# The bridge uses 2341:1002 even when the RA4M1 is not listening in SAM-BA.
timeout 10s "$bossac" "--port=$port" -U -i ||
    fail 'No bootloader information. Double-tap RESET and verify the serial port again.'
printf 'Write command: %q --port=%q -U -e -w %q -R\n' "$bossac" "$port" "$firmware"
if [[ $mode == --check ]]; then
    exit 0
fi

timeout 60s "$bossac" "--port=$port" -U -e -w "$firmware" -R
for ((attempt=0; attempt<30; attempt++)); do
    if lsusb -d cafe:5a13; then
        exec "${runner[@]}" ./t13-pc -count "$count" -out "$PWD/results"
    fi
    sleep 1
done
fail 'Timed out waiting for the T13 USB device cafe:5a13 after reset.'
