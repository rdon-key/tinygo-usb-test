#!/usr/bin/env bash
# No USB access. Exercise inventory, dry-run, record, interruption, and resume state.
set -euo pipefail
root=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)
source "$root/run-mcu-common.sh"
temp=$(mktemp -d)
trap 'rm -rf -- "$temp"' EXIT
all="$temp/all-configurations.tsv"
: > "$all"

for mcu in rp2040 rp2350 ra4m1; do
    batch_mcu=$mcu
    if [[ $mcu == ra4m1 ]]; then batch_schedulers=(tasks); expected=19; else batch_schedulers=(tasks cores); expected=36; fi
    batch_count=5
    inventory=$(batch_inventory)
    printf '%s\n' "$inventory" | awk -v mcu="$mcu" 'BEGIN{FS=OFS="\t"}{print mcu,$1,$2}' >> "$all"
    [[ $(printf '%s\n' "$inventory" | wc -l) -eq $expected ]]
    [[ $(printf '%s\n' "$inventory" | sort -u | wc -l) -eq $expected ]]
    [[ $(printf '%s\n' "$inventory" | head -n 1) == $'t0\ttasks' ]]
    if [[ $mcu == ra4m1 ]]; then
        [[ $(printf '%s\n' "$inventory" | tail -n 1) == $'s2\ttasks' ]]
    else
        [[ $(printf '%s\n' "$inventory" | sed -n '2p') == $'t0\tcores' ]]
        [[ $(printf '%s\n' "$inventory" | tail -n 1) == $'s2\tcores' ]]
    fi
    if [[ $mcu == ra4m1 ]]; then
        [[ $(printf '%s\n' "$inventory" | grep -c '^t15[[:space:]]') -eq 1 ]]
    else
        ! printf '%s\n' "$inventory" | grep -q '^t15[[:space:]]'
    fi
    [[ $(bash "$root/run-$mcu.sh" --dry-run | tail -n 1) == "Firmware configurations: $expected" ]]
done
[[ $(wc -l < "$all") -eq 91 ]]
[[ $(sort -u "$all" | wc -l) -eq 91 ]]

batch_mcu=rp2040 batch_count=5 batch_state="$temp/units.csv"
printf '%s\n' 'key,mcu,test,scheduler,mode,firmware_sha256,command,count,outcome,start,end,elapsed_seconds,log,reason' > "$batch_state"
batch_record 't1-tasks-default' t1 tasks default PASS start end 1 abc command log ''
batch_record 't2-tasks-default' t2 tasks default ERROR start end 1 abc command log 'mock error'
batch_record 't3-tasks-default' t3 tasks default ABORTED start end 1 abc command log 'signal'
batch_record 't16-cores-contention' t16 cores contention NOT_TESTED start end 1 abc command log 'overlap absent'
batch_completed 't1-tasks-default'
! batch_completed 't2-tasks-default'
! batch_completed 't3-tasks-default'
batch_completed 't16-cores-contention'
batch_record 't2-tasks-default' t2 tasks default PASS start end 1 abc command log ''
batch_completed 't2-tasks-default'
batch_run=$temp
batch_now > "$temp/run-start.txt"
batch_summary > /dev/null
grep -q 'PASS=2.*ABORTED=1' "$temp/summary.txt"

printf 'Result   : PASS\n' > "$temp/pass.log"
[[ $(python3 "$batch_data" verdict "$temp/pass.log" 0 s1) == PASS ]]
[[ $(python3 "$batch_data" verdict "$temp/pass.log" 1 s1) == ERROR ]]
[[ $(python3 "$batch_data" verdict "$temp/pass.log" 124 s1) == TIMEOUT ]]
printf 'Result: COMPLETED\nPASS: 5 FAIL: 0 TIMEOUT: 0\n' > "$temp/completed.log"
[[ $(python3 "$batch_data" verdict "$temp/completed.log" 0 t1) == PASS ]]
printf 'Result: SKIPPED\nSKIPPED: 1\n' > "$temp/skipped.log"
[[ $(python3 "$batch_data" verdict "$temp/skipped.log" 77 t11) == SKIP ]]
printf 'RESULT: FAIL\nTIMEOUT=1\n' > "$temp/timeout.log"
[[ $(python3 "$batch_data" verdict "$temp/timeout.log" 1 t12) == TIMEOUT ]]
printf 'RESULT NOT_TESTED\n' > "$temp/nt.log"
[[ $(python3 "$batch_data" verdict "$temp/nt.log" 0 t16) == NOT_TESTED ]]

mkdir -p "$temp/hosts"
for test in {0..16} s1 s2; do
    [[ $test == 15 ]] && continue
    printf '#!/bin/sh\nexit 0\n' > "$temp/hosts/t$test-pc"
    chmod +x "$temp/hosts/t$test-pc"
done
for test in s1 s2; do cp "$temp/hosts/t0-pc" "$temp/hosts/$test-host"; done
batch_hosts="$temp/hosts" batch_manifest="$temp/t16.json" batch_revision=fixture batch_port=1-1.2 batch_power="$temp/receipt.json" batch_sha=fixture
for test in t{0..16} s1 s2; do
    [[ $test == t15 ]] && continue
    if [[ $test == s1 ]]; then mode=size1024--1
    elif [[ $test == s2 ]]; then mode=size20000-pause20--1
    else mode=default; fi
    batch_command "$test" tasks "$mode" "$temp/data" /dev/ttyACM0
    [[ ${#batch_cmd[@]} -gt 0 ]]
done

(trap 'batch_signal=1' TERM; batch_signal=0; kill -TERM "$BASHPID"; [[ $batch_signal == 1 ]])

python3 - "$temp" "$batch_data" <<'PY'
import hashlib,json,pathlib,subprocess,sys
directory=pathlib.Path(sys.argv[1]); tool=sys.argv[2]
binary=directory/'t1-pico-tasks.uf2'; binary.write_bytes(b'fixture')
sha=hashlib.sha256(binary.read_bytes()).hexdigest()
(directory/'results.json').write_text(json.dumps([dict(case='t1',target='pico',scheduler='tasks',sha256=sha)]))
assert subprocess.run(['python3',tool,'artifact',str(directory),'t1','pico','tasks'],capture_output=True).returncode==0
binary.write_bytes(b'corrupt')
assert subprocess.run(['python3',tool,'artifact',str(directory),'t1','pico','tasks'],capture_output=True).returncode!=0
binary=directory/('t16-pico-cores-'+'a'*56+'.uf2'); binary.write_bytes(b'T16')
sha=hashlib.sha256(binary.read_bytes()).hexdigest()
manifest=binary.with_suffix('.json')
manifest.write_text(json.dumps(dict(Test='T16',Target='pico',Scheduler='cores',BuildID='a'*56,FirmwareSHA256=sha)))
assert subprocess.run(['python3',tool,'artifact',str(directory),'t16','pico','cores'],capture_output=True).returncode==0
PY
echo 'batch static tests: PASS'
