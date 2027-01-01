#!/usr/bin/env bash
set -uo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
TINYGO_ROOT="$(cd "$ROOT/../tinygo" && pwd)"
COMPILER="$TINYGO_ROOT/build/tinygo.exe"

export TINYGOROOT="$(cygpath -w "$TINYGO_ROOT")"

OUT="$(mktemp -d "$ROOT/build/compatibility-$(date +%Y%m%d-%H%M%S)-XXXXXXXX")" || exit 1

if [[ ! -f "$COMPILER" ]]; then
    echo "Compiler not found: $COMPILER"
    exit 1
fi

TARGETS=(
    "pico||tasks cores"
    "pico2||tasks cores"
    "arduino-uno-r4-wifi||tasks"
    "arduino-zero||tasks"
    "feather-m4||tasks"
    "pyportal||tasks"
    "grandcentral-m4||tasks"
    "feather-m4-can||tasks"
    "atsame54-xpro||tasks"
    "feather-nrf52840||tasks"
    "esp32s3-generic|usbotg|tasks cores"
    "feather-stm32f405||tasks"
    "nucleo-f401re||tasks"
    "stm32f4disco||tasks"
    "stm32f469disco||tasks"
    "nucleo-f722ze||tasks"
    "nucleo-h753zi||tasks"
    "teensy40||tasks"
    "py32f403xc|py32f403_usb|tasks"
)

TESTS=(
    t{0..16}
    s1 s2
)

CSV="$OUT/results.csv"

"$COMPILER" version > "$OUT/compiler-version.txt"

git -C "$TINYGO_ROOT" rev-parse HEAD \
    > "$OUT/tinygo-commit.txt"

git -C "$TINYGO_ROOT" diff --binary HEAD \
    > "$OUT/tinygo-source.diff"

git -C "$ROOT" rev-parse HEAD \
    > "$OUT/test-commit.txt"

git -C "$ROOT" diff --binary HEAD \
    > "$OUT/test-source.diff"

sha256sum "$COMPILER" \
    > "$OUT/compiler-sha256.txt"

printf '%s\n' \
    'Test,Target,Scheduler,LED,Tags,Opt,Status,Category,Reason,ExitCode,Seconds,Log,Artifact' \
    > "$CSV"

total=0
pass=0
fail=0
unsupported=0
not_tested=0

classify_failure() {
    local log=$1
    if grep -Eiq 'overflow|out of memory|not enough memory|region .* will not fit' "$log"; then
        printf 'memory_constraint'
    elif grep -Eiq 'undefined: machine\.|machine\.[A-Za-z_]+ undefined|has no field or method|not declared by package machine' "$log"; then
        printf 'tinygo_api_difference'
    elif grep -Eiq 'unsupported|not implemented|not supported on|no USB|no usb' "$log"; then
        printf 'mcu_feature'
    elif grep -Eiq 'no Go files|build constraints exclude|cannot find package|module .* not found|undefined:' "$log"; then
        printf 'test_code_dependency'
    else
        printf 'other'
    fi
}

unsupported_reason() {
    local test=$1 target=$2
    case "$test" in
        t13|t14|t16)
            case "$target" in pico|pico2|arduino-uno-r4-wifi) ;; *) printf 'test_requires_rp2_or_ra4m1'; return 0 ;; esac ;;
        t15)
            [[ $target == arduino-uno-r4-wifi ]] || { printf 'ra4m1_fault_injection_only'; return 0; } ;;
    esac
    return 1
}

for entry in "${TARGETS[@]}"; do

    IFS='|' read -r target tags schedulers <<< "$entry"
    if [[ -n ${COMPAT_TARGETS:-} && " $COMPAT_TARGETS " != *" $target "* ]]; then
        continue
    fi

    for scheduler in $schedulers; do
        for test in "${TESTS[@]}"; do
          for led in off on; do
            if [[ $led == on ]]; then
                case "$target" in pico|pico2|arduino-uno-r4-wifi) ;; *) continue ;; esac
            fi

            total=$((total + 1))

            name="$test-$target-$scheduler-led-$led"
            source="$ROOT/$test/firmware"
            log="$OUT/$name.log"
            elf="$OUT/$name.elf"

            start="$(date +%s)"
            rc=""
            status="NOT_TESTED"
            category=""
            reason=""
            build_tags="$tags"
            # S2 uses the ESP32-S3 CDC backend selected by !usbotg.
            if [[ $target == esp32s3-generic && $test == s2 ]]; then build_tags=""; fi
            if [[ $led == on ]]; then build_tags="${build_tags:+$build_tags,}testled"; fi

            if reason="$(unsupported_reason "$test" "$target")"; then
                status="UNSUPPORTED"
                category="test_scope"
                echo "$reason" > "$log"
                unsupported=$((unsupported + 1))
            elif [[ -d "$source" ]]; then
                reason=""

                args=(
                    build
                    "-target=$target"
                    "-scheduler=$scheduler"
                    "-opt=z"
                    "-serial=usb"
                    -o "$(cygpath -w "$elf")"
                )

                if [[ $test == t13 && ( $target == pico || $target == pico2 ) ]]; then
                    args[4]="-serial=none"
                fi
                if [[ -n "$build_tags" ]]; then
                    args+=("-tags=$build_tags")
                fi

                args+=(.)

                (
                    cd "$source" || exit 1
                    "$COMPILER" "${args[@]}"
                ) > "$log" 2>&1

                rc=$?

                if [[ "$rc" -eq 0 && -f "$elf" ]]; then
                    status="PASS"
                    pass=$((pass + 1))
                else
                    status="FAIL"
                    category="$(classify_failure "$log")"
                    reason="build_failed"
                    fail=$((fail + 1))
                fi

            else
                echo "Firmware directory not found: $source" > "$log"
                category="test_code_dependency"
                reason="firmware_directory_missing"
                not_tested=$((not_tested + 1))
            fi

            elapsed=$(( $(date +%s) - start ))

            printf '%s,%s,%s,%s,%s,z,%s,%s,%s,%s,%s,"%s","%s"\n' \
                "$test" "$target" "$scheduler" "$led" "$build_tags" \
                "$status" "$category" "$reason" "$rc" "$elapsed" "$log" "$elf" \
                >> "$CSV"

            printf '[%3d] %-10s %-4s %-25s %-5s %ss\n' \
                "$total" "$status" "$test" "$target" \
                "$scheduler" "$elapsed"

          done
        done
    done
done

{
    echo "TOTAL      : $total"
    echo "PASS       : $pass"
    echo "FAIL       : $fail"
    echo "UNSUPPORTED: $unsupported"
    echo "NOT_TESTED : $not_tested"
    echo "RESULTS    : $CSV"
} | tee "$OUT/summary.txt"

if [[ "$fail" -gt 0 ]]; then
    exit 1
fi

