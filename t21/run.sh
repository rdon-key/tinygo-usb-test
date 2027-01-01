#!/bin/bash
set -Eeuo pipefail
cd "$(dirname "$0")"

count=${1:-1}
port=${2:-1-1.2}
mountpoint=${3:-}
go_command=${GO_COMMAND:-/usr/local/go/bin/go}
run_dir=
finish() {
    local rc=$?
    trap - EXIT
    if [[ -n $run_dir && -f $run_dir/results.csv ]]; then
        python3 - "$run_dir/results.csv" "$count" <<'PY'
import csv, sys
rows = list(csv.DictReader(open(sys.argv[1], newline='')))
counts = {key: sum(row['outcome'] == key for row in rows) for key in ('REPRODUCED', 'NOT_REPRODUCED', 'NOT_TESTED', 'FAIL', 'ERROR')}
print(f'Completed {len(rows)}/{sys.argv[2]} trials; ' + ' '.join(f'{k}={v}' for k, v in counts.items()))
print('CSV: ' + sys.argv[1])
PY
    fi
    exit "$rc"
}
trap finish EXIT
trap 'exit 130' INT
trap 'exit 143' TERM
run_dir="results/$(date +%Y%m%d-%H%M%S)"
[[ ! -e $run_dir ]] || { echo "Result directory exists: $run_dir" >&2; exit 1; }
mkdir -p "$run_dir"
exec > >(tee "$run_dir/console.log") 2>&1
[[ $count =~ ^[1-9][0-9]*$ && -n $mountpoint ]] || { echo 'usage: bash run.sh [count] [USB-port] [BOOTSEL-mount]' >&2; exit 2; }
for cmd in python3 sha256sum sed tail tee; do
    command -v "$cmd" >/dev/null || { echo "Missing command: $cmd" >&2; exit 1; }
done
[[ -x $go_command ]] || { echo "Missing Go compiler: $go_command" >&2; exit 1; }
common="$(cd ../.. && pwd)/run-mcu-common.sh"
[[ -r $common ]] || { echo "Missing shared runner: $common"; exit 1; }
source "$common"
batch_mcu=rp2040
batch_port=$port
batch_mount=$mountpoint
python3 - <<'PY'
import hashlib, json, pathlib
m = json.loads(pathlib.Path('manifest.json').read_text())
f = pathlib.Path('t21-pico-tasks.uf2').read_bytes()
assert m['Target'] == 'pico' and m['Scheduler'] == 'tasks' and m['ExitCode'] == 0
assert hashlib.sha256(f).hexdigest() == m['FirmwareSHA256']
assert m['BuildID'].encode() in b''.join(f[i+32:i+32+int.from_bytes(f[i+16:i+20], 'little')] for i in range(0, len(f), 512))
print('firmware hash and embedded BuildID verified')
PY

"$go_command" build -o "$run_dir/t21-pc" ./pc
build_id=$(python3 -c 'import json; print(json.load(open("manifest.json"))["BuildID"])')
printf 'trial,start,end,port,build_id,token,outcome,detail,pre_completions,pre_stops,pre_buffer,post_reset_completions,post_reset_stops,stop_buffer,post_write_buffer,received_packet\n' > "$run_dir/results.csv"

for ((i=1; i<=count; i++)); do
    echo "[$i/$count] Flashing Pico on $port using batch_flash"
    if ! batch_flash t21-pico-tasks.uf2 2>&1 | tee "$run_dir/trial-$i-flash.log"; then
        echo "Stopped after flash error; see $run_dir/trial-$i-flash.log"
        exit 1
    fi
    if ! batch_wait_id '2e8a 000a' 2>&1 | tee "$run_dir/trial-$i-enumeration.log"; then
        echo "Stopped after enumeration error; see $run_dir/trial-$i-enumeration.log"
        exit 1
    fi
    csv="$run_dir/trial-$i.csv"
    echo "[$i/$count] Testing pending MIDI IN across Bus Reset"
    "$run_dir/t21-pc" -port "$port" -build-id "$build_id" -out "$csv" > "$run_dir/trial-$i.log" 2>&1 || rc=$?
    if [[ ! -f $csv ]]; then echo "Trial failed before CSV: $run_dir/trial-$i.log" >&2; exit 1; fi
    tail -n 1 "$csv" | sed "s/^/$i,/" >> "$run_dir/results.csv"
    cat "$run_dir/trial-$i.log"
    if [[ ${rc:-0} -ne 0 ]]; then echo "Stopped after trial $i; see $run_dir" >&2; exit 1; fi
    unset rc
done
echo "Results: $run_dir/results.csv"
