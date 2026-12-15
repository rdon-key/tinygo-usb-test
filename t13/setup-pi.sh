#!/usr/bin/env bash
set -euo pipefail

usage() {
    echo 'Usage: bash setup-pi.sh [--build-only | --usb-only | --ra4m1-tools]'
}

if (( $# > 1 )); then
    usage >&2
    exit 2
fi
case "${1:-}" in
    ""|--build-only|--usb-only|--ra4m1-tools) mode=${1:-full} ;;
    -h|--help) usage; exit 0 ;;
    *) usage >&2; exit 2 ;;
esac
if [[ $(uname -s) != Linux ]]; then
    echo 'Run this script on the Raspberry Pi (Linux).' >&2
    exit 2
fi

cd -- "$(dirname -- "${BASH_SOURCE[0]}")"

setup_usb() {
    if (( EUID == 0 )); then
        echo 'Run setup as the test user. The script calls sudo for administrative steps.' >&2
        return 2
    fi

    local account owner group results rule
    account=$(id -un)
    owner="$(id -u):$(id -g)"
    rule=72-cdctest-t13.rules
    [[ -f $rule ]] || { echo "Missing udev rule: $rule" >&2; return 2; }

    sudo groupadd --force plugdev
    group=$(getent group plugdev | cut -d: -f3)
    if [[ " $(id -G "$account") " != *" $group "* ]]; then
        sudo usermod -aG plugdev "$account"
    fi
    sudo install -o root -g root -m 0644 -- "$rule" "/etc/udev/rules.d/$rule"
    sudo udevadm control --reload-rules
    sudo udevadm trigger --action=change --subsystem-match=usb \
        --attr-match=idVendor=cafe --attr-match=idProduct=5a13 --settle

    local result_dirs=("$PWD/results" "$PWD/results-sudo")
    # The host binary's default -out is ./t13/results when run directly.
    if [[ ! -L $PWD/t13 ]] && sudo test -d "$PWD/t13/results" &&
        sudo test ! -L "$PWD/t13/results"; then
        if [[ ! -x $PWD/t13 ]]; then
            sudo chown -h --from=0 -- "$owner" "$PWD/t13"
        fi
        result_dirs+=("$PWD/t13/results")
    fi
    for results in "${result_dirs[@]}"; do
        if [[ -d $results && ! -L $results ]]; then
            sudo chown -h --from=0 -- "$owner" "$results"
            sudo find "$results" -maxdepth 1 -type f -uid 0 -name 't13-*.csv' \
                -exec chown -h --from=0 -- "$owner" {} +
        fi
    done

    if [[ " $(id -G) " != *" $group "* ]]; then
        echo 'Reconnect SSH or sign in again to activate plugdev membership.'
    fi
}

if [[ $mode == --usb-only ]]; then
    setup_usb
    exit
fi

if [[ $mode == --ra4m1-tools ]]; then
    version=1.9.1-arduino7
    case "$(dpkg --print-architecture)" in
        arm64)
            platform=linux_arm64
            sha256=485726288c5aa2acea1074b27d0f7dd2f9386dc9d8dd71241b30904062e1f2a4
            ;;
        armhf)
            platform=linux_arm
            sha256=6831d830af16ae93f46e3304470a41884ceeec68db0cbe67e9e1ac57edba1cb3
            ;;
        *) echo 'The RA4M1 tool setup supports Raspberry Pi OS/Debian arm64 and armhf.' >&2; exit 2 ;;
    esac
    tool="./tools/bossac-$version"
    if [[ ! -x $tool ]]; then
        command -v curl >/dev/null || { echo 'Install the curl package for this download.' >&2; exit 2; }
        temporary=$(mktemp -d)
        trap 'rm -f -- "$temporary/bossac.tar.gz" "$temporary/bossac"; rmdir -- "$temporary"' EXIT
        url="https://downloads.arduino.cc/tools/bossac/bossac-$version-$platform.tar.gz"
        curl --fail --show-error --silent --location --max-time 60 -o "$temporary/bossac.tar.gz" "$url"
        printf '%s  %s\n' "$sha256" "$temporary/bossac.tar.gz" | sha256sum -c
        tar -xOzf "$temporary/bossac.tar.gz" "$platform/bossac" >"$temporary/bossac"
        mkdir -p tools
        install -m 0755 -- "$temporary/bossac" "$tool"
    fi
    "$tool" --version
    exit
fi

unset GOOS GOARCH
export GOTOOLCHAIN=local GOWORK=off CGO_ENABLED=1

go_is_supported() {
    local version
    version=$("$1" env GOVERSION 2>/dev/null) &&
        [[ $version =~ ^go([0-9]+)\.([0-9]+)(\.[0-9]+)?$ ]] &&
        (( BASH_REMATCH[1] > 1 || (BASH_REMATCH[1] == 1 && BASH_REMATCH[2] >= 20) ))
}

go_bin=go
if ! go_is_supported "$go_bin" && go_is_supported /usr/local/go/bin/go; then
    go_bin=/usr/local/go/bin/go
fi

if [[ $mode == full ]]; then
    sudo apt-get update
    packages=(build-essential pkg-config libusb-1.0-0-dev usbutils util-linux udev)
    if ! go_is_supported "$go_bin"; then
        candidate=$(LC_ALL=C apt-cache policy golang-go | awk '/Candidate:/ {print $2}')
        if [[ -z $candidate || $candidate == '(none)' ]] ||
            ! dpkg --compare-versions "${candidate#*:}" ge '1.20~'; then
            echo 'APT has no Go 1.20+ candidate. See README.md for Go installation.' >&2
            exit 2
        fi
        packages+=(golang-go)
        go_bin=/usr/bin/go
    fi
    sudo apt-get install --no-install-recommends -y "${packages[@]}"
fi

if ! go_is_supported "$go_bin"; then
    echo 'Go 1.20 or newer is required. See README.md for installation.' >&2
    exit 2
fi
"$go_bin" version
printf 'libusb '
pkg-config --modversion libusb-1.0
"$go_bin" test ./pc ./internal/protocol
"$go_bin" build -o ./t13-pc ./pc
if [[ $mode == full ]]; then
    setup_usb
fi
