#!/usr/bin/env bash
# Shared Raspberry Pi runner. Source through run-rp*.sh; no build or permission changes.
set -uo pipefail

batch_root=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)
batch_data="$batch_root/scripts/batch-data.py"

batch_usage() {
    cat <<'EOF'
Options: --count N (default 5) --port BUS-PORT --artifacts DIR --hosts DIR
         --mount DIR (RP2 BOOTSEL volume) --auto-flash (RP2 only)
         --bossac FILE --boot-port TTY (RA4M1)
         --power-config FILE (verified T11 receipt) --revision TEXT (T15 build)
         --sudo-libusb --results DIR --resume DIR
         --dry-run
The physical USB port (e.g. 1-1.2) is required for real execution.
Firmware and host binaries must already be built. No automatic rebuild occurs.
EOF
}

batch_now() { date --iso-8601=seconds; }
batch_seconds() { date +%s; }

batch_inventory() {
    local test sched
    for test in {0..16}; do
        if [[ $batch_mcu != ra4m1 && $test == 15 ]]; then continue; fi
        for sched in "${batch_schedulers[@]}"; do
            printf 't%s\t%s\n' "$test" "$sched"
        done
    done
    for test in s1 s2; do
        for sched in "${batch_schedulers[@]}"; do printf '%s\t%s\n' "$test" "$sched"; done
    done
}

batch_modes() {
    case $1 in
        t5) printf '%s\n' raw serialized ;;
        t14) printf '%s\n' baseline same cycle reset ;;
        t16) printf '%s\n' normal; [[ $2 == cores ]] && printf '%s\n' contention ;;
        s1) local n; for n in $(seq 1 "$batch_count"); do printf 'size1024--%s\nsize2048--%s\n' "$n" "$n"; done ;;
        s2) local n; for n in $(seq 1 "$batch_count"); do printf 'size64-pause0--%s\nsize20000-pause0--%s\nsize20000-pause20--%s\n' "$n" "$n" "$n"; done ;;
        *) printf '%s\n' default ;;
    esac
}

batch_host() {
    local name=$1 path
    if [[ $name == s1 || $name == s2 ]]; then
        path="$batch_hosts/$name-host"
        [[ -x $path ]] && { printf '%s' "$path"; return 0; }
    fi
    for path in "$batch_hosts/$name-pc" "$batch_hosts/$name-host"; do
        [[ -x $path ]] && { printf '%s' "$path"; return 0; }
    done
    return 1
}

batch_artifact() {
    local output binary manifest sha
    output=$(python3 "$batch_data" artifact "$batch_artifacts" "$1" "$batch_target" "$2") || return 1
    IFS=$'\t' read -r binary manifest sha <<< "$output"
    [[ -f $binary && -n $sha ]] || return 1
    batch_binary=$binary batch_manifest=$manifest batch_sha=$sha
}

batch_expected_id() {
    case $1 in
        t13) printf 'cafe 5a13' ;;
        t14) printf 'cafe 5a14' ;;
        t15) printf 'cafe 5a15' ;;
        t16) printf 'cafe 5a16' ;;
        *) [[ $batch_mcu == ra4m1 ]] && printf '2341 1002' || printf '2e8a 000a' ;;
    esac
}

batch_power_ready() {
    [[ -n $batch_power && -r $batch_power ]] || return 1
    command -v uhubctl >/dev/null || return 1
    python3 - "$batch_power" <<'PY'
import json,sys
try:
    c=json.load(open(sys.argv[1],encoding='utf-8'))
    ready=all(c.get(k) is True for k in ('physical_vbus_verified','exclusive_verified','exact_hub_only_verified'))
    ready=ready and bool(c.get('hub')) and 1 <= int(c.get('port',0)) <= 31
    sys.exit(0 if ready else 1)
except (OSError,ValueError,TypeError,json.JSONDecodeError):
    sys.exit(1)
PY
}

batch_usb_id() {
    local dir="/sys/bus/usb/devices/$batch_port"
    [[ -r $dir/idVendor && -r $dir/idProduct ]] || return 1
    printf '%s %s' "$(<"$dir/idVendor")" "$(<"$dir/idProduct")"
}

batch_wait_id() {
    local expected=$1 deadline=$((SECONDS+20)) actual
    while (( SECONDS <= deadline )); do
        udevadm settle --timeout=3 >/dev/null 2>&1 || true
        actual=$(batch_usb_id) || actual=''
        if [[ $actual == "$expected" ]]; then
            if [[ $batch_mcu != ra4m1 || ! -n ${batch_before_devnum:-} || $(<"/sys/bus/usb/devices/$batch_port/devnum") != "$batch_before_devnum" ]]; then return 0; fi
        fi
        sleep 1
    done
    printf 'USB timeout at %s: expected %s, observed %s\n' "$batch_port" "$expected" "$actual" >&2
    return 1
}

batch_serial() {
    local tty path
    for tty in /sys/class/tty/ttyACM*; do
        [[ -e $tty/device ]] || continue
        path=$(readlink -f "$tty/device")
        if [[ $path == *"/$batch_port/"* || $path == *"/$batch_port:"* ]]; then
            [[ -r /dev/${tty##*/} && -w /dev/${tty##*/} ]] || return 1
            printf '/dev/%s' "${tty##*/}"
            return 0
        fi
    done
    return 1
}

batch_tty_on_port() {
    local path
    path=$(readlink -f "/sys/class/tty/${1##*/}/device") || return 1
    [[ $path == *"/$batch_port/"* || $path == *"/$batch_port:"* ]]
}

batch_usb_access() {
    local dir="/sys/bus/usb/devices/$batch_port" bus dev path
    [[ -r $dir/busnum && -r $dir/devnum ]] || return 1
    printf -v bus '%03d' "$(<"$dir/busnum")"
    printf -v dev '%03d' "$(<"$dir/devnum")"
    path="/dev/bus/usb/$bus/$dev"
    [[ -r $path && -w $path ]]
}

batch_confirm() {
    local answer
    printf '%s [type READY]: ' "$1" >&2
    read -r answer < /dev/tty || return 1
    [[ $answer == READY ]]
}

batch_flash() {
    local binary=$1 expected_id=${2:-} current_id=${3:-${2:-}} boot_id info source block_path
    local mode=${batch_flash_mode:-manual} expected_boot tty deadline
    if [[ $mode == auto ]]; then
        [[ $batch_port =~ ^[0-9]+-[0-9]+(\.[0-9]+)*$ && -n $batch_mount && -r $binary && -n $expected_id ]] || {
            echo 'Auto flash requires a physical port, mount path, readable UF2 and expected runtime ID' >&2; return 1;
        }
        case $batch_mcu in
            rp2040) expected_boot='2e8a 0003' ;;
            rp2350) expected_boot='2e8a 000f' ;;
            *) echo 'Auto flash is only supported on RP2' >&2; return 1 ;;
        esac
        boot_id=$(batch_usb_id) || { echo 'No device on the selected USB port' >&2; return 1; }
        if [[ $boot_id != "$expected_boot" ]]; then
            [[ $boot_id == "$current_id" ]] || { echo "Unexpected device on $batch_port: $boot_id" >&2; return 1; }
            tty=$(batch_serial) || { echo 'Target CDC port missing or inaccessible' >&2; return 1; }
            batch_tty_on_port "$tty" && [[ $(batch_usb_id) == "$current_id" ]] || return 1
            timeout 5s stty -F "$tty" 1200 hupcl || { echo '1200-baud BOOTSEL request failed' >&2; return 1; }
            batch_wait_id "$expected_boot" || return 1
        fi
        deadline=$((SECONDS+20))
        until [[ $(findmnt -n -o TARGET -M "$batch_mount") == "$(realpath -m "$batch_mount")" && -r $batch_mount/INFO_UF2.TXT ]]; do
            (( SECONDS < deadline )) || { echo "BOOTSEL mount timeout: $batch_mount" >&2; return 1; }
            sleep 1
        done
    fi
    batch_before_devnum=''
    if [[ $batch_mcu == ra4m1 ]]; then
        batch_confirm "Double-reset the identified UNO on $batch_port; bootloader tty $batch_boot_port" || return 1
        batch_wait_id '2341 1002' || return 1
        batch_tty_on_port "$batch_boot_port" || { echo 'Bootloader tty is not on the selected physical port' >&2; return 1; }
        [[ -r $batch_boot_port && -w $batch_boot_port ]] || { echo 'Bootloader tty lacks read/write access' >&2; return 1; }
        batch_before_devnum=$(<"/sys/bus/usb/devices/$batch_port/devnum")
        timeout 10s "$batch_bossac" "--port=$batch_boot_port" -U -i || return 1
        timeout 60s "$batch_bossac" "--port=$batch_boot_port" -U -e -w "$binary" -R || return 1
    else
        if [[ $mode != auto ]]; then
            batch_confirm "Put the identified $batch_mcu on $batch_port into BOOTSEL and mount $batch_mount" || return 1
        fi
        boot_id=$(batch_usb_id) || return 1
        [[ $boot_id == '2e8a 0003' || $boot_id == '2e8a 000f' ]] || { echo "Unexpected BOOTSEL USB ID: $boot_id" >&2; return 1; }
        info="$batch_mount/INFO_UF2.TXT"
        [[ -r $info && -w $batch_mount ]] || { echo 'BOOTSEL mount missing or unwritable' >&2; return 1; }
        [[ $(findmnt -n -o TARGET -T "$batch_mount") == "$(realpath "$batch_mount")" ]] || { echo 'BOOTSEL path is not a mountpoint' >&2; return 1; }
        source=$(findmnt -n -o SOURCE -T "$batch_mount") || return 1
        source=$(readlink -f "$source") || return 1
        block_path=$(readlink -f "/sys/class/block/${source##*/}") || return 1
        [[ $block_path == *"/$batch_port/"* || $block_path == *"/$batch_port:"* ]] || { echo 'BOOTSEL volume is not on the selected USB port' >&2; return 1; }
        if [[ $batch_mcu == rp2040 ]]; then
            grep -Eiq '^Board-ID:[[:space:]]*RPI-RP2[[:space:]]*$' "$info" || return 1
            [[ $boot_id == '2e8a 0003' ]] || return 1
        else
            grep -Eiq '^Board-ID:.*RP2350' "$info" || return 1
            [[ $boot_id == '2e8a 000f' ]] || return 1
        fi
        if [[ $mode == auto ]]; then
            [[ $(batch_usb_id) == "$expected_boot" && $(findmnt -n -o SOURCE -M "$batch_mount") == "$source" ]] || {
                echo 'BOOTSEL device or mount changed before copy' >&2; return 1;
            }
            timeout 20s cp -- "$binary" "$batch_mount/" || { echo 'UF2 copy failed or timed out' >&2; return 1; }
            if findmnt -n -M "$batch_mount" >/dev/null; then
                timeout 20s sync -f "$batch_mount" || ! findmnt -n -M "$batch_mount" >/dev/null || {
                    echo 'UF2 flush failed or timed out' >&2; return 1;
                }
            fi
            batch_wait_id "$expected_id" || return 1
        else
            cp -- "$binary" "$batch_mount/" || return 1
        fi
    fi
    return 0
}

batch_command() {
    local test=$1 sched=$2 mode=$3 out=$4 serial=$5 exe
    batch_cmd=()
    if [[ $test == t15 ]]; then
        batch_cmd=(python3 "$batch_root/t15/pc/run.py" --revision "$batch_revision" --count "$batch_count" --out "$out")
        return
    fi
    exe=$(batch_host "$test") || return 1
    batch_cmd=("$exe")
    case $test in
        t0) batch_cmd+=(-port "$serial" -count "$batch_count" -hold 1s) ;;
        t1) batch_cmd+=(-port "$serial" -count "$batch_count" -timeout 5s -interval 100ms -csv "$out.csv") ;;
        t2|t6) batch_cmd+=(-port "$serial" -count "$batch_count" -csv "$out.csv") ;;
        t3) batch_cmd+=(-port "$serial" -count "$batch_count" -burst 32 -window 4 -request-interval 0 -csv "$out.csv") ;;
        t4) batch_cmd+=(-port "$serial" -count "$batch_count" -frames 32 -csv "$out.csv") ;;
        t5) batch_cmd+=(-port "$serial" -count "$batch_count" -frames 32 -producers 2 -mode "$mode" -csv "$out.csv") ;;
        t7|t8|t9|t10) batch_cmd+=(-port "$serial" -count "$batch_count" -offsets 20ms,50ms,100ms -off 750ms -reconnect 15s -csv "$out.csv") ;;
        t11) batch_cmd+=(-port "$serial" -count "$batch_count" -power-config "$batch_power" -off 1s -reconnect 15s -csv "$out.csv") ;;
        t12) batch_cmd+=(-port "$serial" -size 4096 -pause 1s -observe 3s -count "$batch_count" -out "$out") ;;
        t13) batch_cmd+=(-count "$batch_count" -out "$out") ;;
        t14) batch_cmd+=(-mode "$mode" -count "$batch_count" -out "$out" -board "$batch_mcu" -mcu "$batch_mcu" -tinygo-commit "$batch_revision" -firmware-sha256 "$batch_sha") ;;
        t16) batch_cmd+=(-manifest "$batch_manifest" -port "$batch_port" -count "$batch_count" -out "$out"); [[ $mode == contention ]] && batch_cmd+=(-cdc-tx-reset) ;;
        s1) mode=${mode%%--*}; batch_cmd+=(-port "$serial" -size "${mode#size}") ;;
        s2) mode=${mode%%--*}; local size=${mode#size} pause; pause=${size#*-pause}; size=${size%%-*}; batch_cmd+=(-port "$serial" -size "$size" -pause-ms "$pause") ;;
        *) return 1 ;;
    esac
    return 0
}

batch_record() {
    local key=$1 test=$2 sched=$3 mode=$4 outcome=$5 start=$6 end=$7 elapsed=$8 sha=$9 command=${10} log=${11} reason=${12} trials=$batch_count
    [[ $test == s1 || $test == s2 ]] && trials=1
    python3 - "$batch_state" "$key" "$batch_mcu" "$test" "$sched" "$mode" "$sha" "$command" "$trials" "$outcome" "$start" "$end" "$elapsed" "$log" "$reason" <<'PY'
import csv,sys
with open(sys.argv[1], 'a', newline='', encoding='utf-8') as f:
    csv.writer(f).writerow(sys.argv[2:])
PY
}

batch_summary() {
    python3 - "$batch_state" "$batch_run/summary.txt" "$batch_run/run-start.txt" <<'PY'
import collections,csv,datetime,sys
with open(sys.argv[1],newline='',encoding='utf-8') as f:
    rows=list(csv.DictReader(f))
latest={r['key']:r for r in rows}
counts=collections.Counter(r['outcome'] for r in latest.values())
summary=' '.join(f'{key}={counts[key]}' for key in ('PASS','FAIL','ERROR','TIMEOUT','NOT_TESTED','SKIP','ABORTED'))
started=datetime.datetime.fromisoformat(open(sys.argv[3],encoding='utf-8').read().strip())
ended=datetime.datetime.now(datetime.timezone.utc)
text=f'Start={started.isoformat()} End={ended.isoformat()} Elapsed={(ended-started).total_seconds():.0f}s\nRecorded units={len(latest)}; {summary}\n'
open(sys.argv[2],'w',encoding='utf-8').write(text)
print(text,end='')
PY
}

batch_completed() {
    python3 - "$batch_state" "$1" <<'PY'
import csv,sys
with open(sys.argv[1],newline='',encoding='utf-8') as f:
    rows=[r for r in csv.DictReader(f) if r['key']==sys.argv[2]]
status=rows[-1]['outcome'] if rows else ''
complete=status in ('PASS','SKIP') or (status=='NOT_TESTED' and sys.argv[2]=='t16-cores-contention')
sys.exit(0 if complete else 1)
PY
}

batch_main() {
    local option test sched mode key output serial start end elapsed rc verdict command log reason
    local runtime_id='' expected_id flash_config=''
    batch_count=5 batch_port='' batch_artifacts="$batch_root/build/all91-20261226-192930" batch_hosts="$batch_root/build"
    batch_mount='' batch_bossac='' batch_boot_port='' batch_power='' batch_revision='' batch_sudo=0 batch_results="$batch_root/results/batch"
    batch_resume='' batch_dry=0 batch_flash_mode=manual
    while (( $# )); do
        option=$1; shift
        case $option in
            --count) batch_count=${1:?}; shift ;;
            --port) batch_port=${1:?}; shift ;;
            --artifacts) batch_artifacts=${1:?}; shift ;;
            --hosts) batch_hosts=${1:?}; shift ;;
            --mount) batch_mount=${1:?}; shift ;;
            --auto-flash) batch_flash_mode=auto ;;
            --bossac) batch_bossac=${1:?}; shift ;;
            --boot-port) batch_boot_port=${1:?}; shift ;;
            --power-config) batch_power=${1:?}; shift ;;
            --revision) batch_revision=${1:?}; shift ;;
            --results) batch_results=${1:?}; shift ;;
            --resume) batch_resume=${1:?}; shift ;;
            --dry-run) batch_dry=1 ;;
            --sudo-libusb) batch_sudo=1 ;;
            -h|--help) batch_usage; return 0 ;;
            *) echo "Unknown option: $option" >&2; return 2 ;;
        esac
    done
    cd "$batch_root" || return 2
    [[ $batch_count =~ ^[1-9][0-9]*$ ]] || { echo 'count must be positive' >&2; return 2; }
    (( batch_count <= 100 )) || { echo 'T14 limits --count to 100' >&2; return 2; }
    case $batch_mcu in
        rp2040) batch_target=pico; batch_schedulers=(tasks cores) ;;
        rp2350) batch_target=pico2; batch_schedulers=(tasks cores) ;;
        ra4m1) batch_target=arduino-uno-r4-wifi; batch_schedulers=(tasks) ;;
        *) return 2 ;;
    esac
    batch_artifacts=$(realpath -m "$batch_artifacts") batch_hosts=$(realpath -m "$batch_hosts")
    if (( batch_dry )); then
        local total=0
        while IFS=$'\t' read -r test sched; do
            total=$((total+1))
            printf '%02d %s/%s' "$total" "$test" "$sched"
            while IFS= read -r mode; do printf ' %s' "$mode"; done < <(batch_modes "$test" "$sched")
            [[ $test == t11 && -z $batch_power ]] && printf ' [SKIP: verified power equipment not supplied]'
            printf '\n'
        done < <(batch_inventory)
        printf 'Firmware configurations: %d\n' "$total"
        return 0
    fi
    [[ $batch_port =~ ^[0-9]+-[0-9]+(\.[0-9]+)*$ ]] || { echo 'invalid physical --port' >&2; return 2; }
    for option in python3 sha256sum udevadm timeout realpath findmnt seq tee cp readlink grep mktemp; do command -v "$option" >/dev/null || { echo "Missing $option" >&2; return 2; }; done
    [[ -r $batch_artifacts/results.json ]] || { echo 'Missing firmware results.json' >&2; return 2; }
    if [[ $batch_mcu == ra4m1 ]]; then
        [[ $batch_flash_mode != auto ]] || { echo '--auto-flash is only supported on RP2' >&2; return 2; }
        [[ -x $batch_bossac && -n $batch_boot_port ]] || { echo 'RA4M1 needs --bossac and --boot-port' >&2; return 2; }
        [[ -n $batch_revision ]] || { echo 'RA4M1 T15 needs --revision from the actual TinyGo build' >&2; return 2; }
    else
        [[ -n $batch_mount && ( $batch_flash_mode == auto || -d $batch_mount ) ]] || { echo 'RP2 needs --mount' >&2; return 2; }
    fi
    batch_t11_ready=0
    batch_power_ready && batch_t11_ready=1
    if (( batch_sudo )); then command -v sudo >/dev/null && sudo -n true || { echo 'sudo -n unavailable' >&2; return 2; }; fi
    # Verify every artifact and executable before touching the board.
    local fingerprints='' host_path host_sha manifest_sha power_sha=''
    [[ -r $batch_power ]] && power_sha=$(sha256sum "$batch_power")
    while IFS=$'\t' read -r test sched; do
        [[ $test == t11 && $batch_t11_ready == 0 ]] && continue
        batch_artifact "$test" "$sched" || return 2
        if [[ $test == t15 ]]; then host_path="$batch_root/t15/pc/run.py"
        else host_path=$(batch_host "$test") || { echo "Missing host: $test" >&2; return 2; }; fi
        [[ -r $host_path ]] || return 2
        host_sha=$(sha256sum "$host_path"); host_sha=${host_sha%% *}
        manifest_sha='-'
        [[ $batch_manifest == '-' ]] || { manifest_sha=$(sha256sum "$batch_manifest"); manifest_sha=${manifest_sha%% *}; }
        fingerprints+="$test/$sched $batch_sha $host_sha $manifest_sha"$'\n'
    done < <(batch_inventory)
    [[ $batch_flash_mode != auto ]] || flash_config='|auto'
    if [[ -n $batch_resume ]]; then
        batch_run=$(realpath -m "$batch_resume")
        [[ -f $batch_run/config.txt && -f $batch_run/units.csv && -f $batch_run/build-fingerprints.tsv ]] || { echo 'Invalid resume directory' >&2; return 2; }
        [[ $(<"$batch_run/config.txt") == "$batch_mcu|$batch_count|$batch_port|$batch_artifacts|$batch_hosts|$batch_mount|$batch_bossac|$batch_boot_port|$batch_power|$power_sha|$batch_revision|$batch_sudo$flash_config" ]] || { echo 'Resume configuration mismatch' >&2; return 2; }
        [[ $(<"$batch_run/build-fingerprints.tsv") == "${fingerprints%$'\n'}" ]] || { echo 'Resume artifact or host hash mismatch' >&2; return 2; }
    else
        mkdir -p "$batch_results" || return 2
        batch_run=$(mktemp -d "$batch_results/${batch_mcu}-$(date +%Y%m%dT%H%M%S)-XXXXXX") || return 2
        printf '%s\n' "$batch_mcu|$batch_count|$batch_port|$batch_artifacts|$batch_hosts|$batch_mount|$batch_bossac|$batch_boot_port|$batch_power|$power_sha|$batch_revision|$batch_sudo$flash_config" > "$batch_run/config.txt"
        printf '%s' "$fingerprints" > "$batch_run/build-fingerprints.tsv"
        batch_now > "$batch_run/run-start.txt"
        printf '%s\n' 'key,mcu,test,scheduler,mode,firmware_sha256,command,count,outcome,start,end,elapsed_seconds,log,reason' > "$batch_run/units.csv"
    fi
    batch_state="$batch_run/units.csv"
    batch_signal=0
    trap 'batch_signal=1' INT TERM
    echo "Run: $batch_run"
    local begin=$SECONDS completed=0 total=0
    while IFS=$'\t' read -r test sched; do
        while IFS= read -r mode; do total=$((total+1)); done < <(batch_modes "$test" "$sched")
    done < <(batch_inventory)
    while IFS=$'\t' read -r test sched; do
        while IFS= read -r mode; do
            if [[ $batch_signal == 1 ]]; then batch_summary; return 130; fi
            key="$test-$sched-$mode"
            if batch_completed "$key"; then completed=$((completed+1)); continue; fi
            start=$(batch_now); local tick=$SECONDS
            output="$batch_run/$key-$(date +%Y%m%dT%H%M%S)-$$"
            mkdir -p "$output" || return 2
            log="$output/console.log" reason=''
            if [[ $test == t11 && $batch_t11_ready == 0 ]]; then
                verdict=SKIP reason='verified isolated VBUS hub, uhubctl, or valid power receipt not available'
                printf '%s\n' "$reason" > "$log"
                batch_sha=''; command=''
            else
                batch_artifact "$test" "$sched" || return 2
                echo "[$((completed+1))/$total] $batch_mcu $test/$sched/$mode count=$batch_count elapsed=$((SECONDS-begin))s"
                expected_id=$(batch_expected_id "$test")
                if ! batch_flash "$batch_binary" "$expected_id" "${runtime_id:-$expected_id}" 2>&1 | tee "$output/flash.log"; then
                    verdict=ERROR reason='flash/bootloader identification failed'; command='flash'; cp -- "$output/flash.log" "$log"
                elif [[ $batch_flash_mode != auto ]] && ! batch_wait_id "$expected_id" > "$output/enumeration.log" 2>&1; then
                    verdict=TIMEOUT reason='runtime USB enumeration timed out'; command='enumeration'; cp -- "$output/enumeration.log" "$log"
                else
                    runtime_id=$expected_id
                    serial=''
                    if [[ $test != t13 && $test != t14 && $test != t15 && $test != t16 ]]; then
                        serial=$(batch_serial) || { verdict=ERROR; reason='CDC tty missing or lacks read/write access'; }
                    fi
                    if [[ -z ${verdict:-} ]]; then
                        batch_command "$test" "$sched" "$mode" "$output/data" "$serial" || { verdict=ERROR; reason='host command unavailable'; }
                    fi
                    if [[ -z ${verdict:-} ]]; then
                        if [[ $test == t13 || $test == t14 || $test == t15 || $test == t16 ]]; then
                            if (( batch_sudo )); then batch_cmd=(sudo -n -- "${batch_cmd[@]}")
                            elif ! batch_usb_access; then verdict=ERROR; reason='libusb node lacks read/write access'; fi
                        fi
                    fi
                    if [[ -z ${verdict:-} ]]; then
                        batch_cmd=(timeout --signal=TERM --kill-after=5s 15m "${batch_cmd[@]}")
                        printf -v command '%q ' "${batch_cmd[@]}"
                        printf '%s\n' "$command" > "$output/command.txt"
                        if [[ $test == t0 ]]; then export CDCTEST_CSV="$output/t0.csv"; fi
                        "${batch_cmd[@]}" 2>&1 | tee "$log"; rc=${PIPESTATUS[0]}
                        unset CDCTEST_CSV
                        verdict=$(python3 "$batch_data" verdict "$log" "$rc" "$test") || verdict=ERROR
                        [[ $verdict == SKIP ]] && reason='host reported unavailable equipment or unsupported execution condition; see log'
                        if [[ $verdict == VISUAL ]]; then
                            local visual
                            printf 'T0: verify every LED sequence [PASS/FAIL/NOT_TESTED]: ' >&2
                            read -r visual < /dev/tty || visual=NOT_TESTED
                            case $visual in PASS|FAIL|NOT_TESTED) verdict=$visual ;; *) verdict=NOT_TESTED ;; esac
                            printf 'Visual result: %s\n' "$verdict" >> "$log"
                        fi
                        [[ $verdict == PASS || $verdict == NOT_TESTED ]] || reason="host exit=$rc; inspect log"
                    fi
                fi
            fi
            end=$(batch_now); elapsed=$((SECONDS-tick))
            [[ $batch_signal == 1 ]] && { verdict=ABORTED; reason='signal received'; }
            batch_record "$key" "$test" "$sched" "$mode" "$verdict" "$start" "$end" "$elapsed" "${batch_sha:-}" "${command:-}" "$log" "$reason"
            echo "$test/$sched/$mode $verdict elapsed=${elapsed}s log=$log"
            if [[ $verdict == FAIL || $verdict == ERROR || $verdict == TIMEOUT || $verdict == ABORTED ]]; then
                batch_summary
                echo "Stopped. Resume with --resume '$batch_run' after investigation." >&2
                return 1
            fi
            if [[ $verdict == NOT_TESTED && ! ( $test == t16 && $mode == contention ) ]]; then
                batch_summary
                echo 'Stopped on NOT_TESTED outside T16 contention.' >&2
                return 1
            fi
            completed=$((completed+1)); verdict='' command='' batch_sha=''
        done < <(batch_modes "$test" "$sched")
    done < <(batch_inventory)
    batch_summary
    echo "Finished $completed units in $((SECONDS-begin))s. Results: $batch_run"
}
