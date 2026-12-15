# TinyGo USB CDC Test Management

T0 is a visual LED check, and T1 establishes the baseline for normal PING/PONG
communication. T2 and later are independent stress and transition tests.
See [T0](t0/README.md) and [T1](t1/README.md) for their specifications.

In T13, libusb on a Raspberry Pi sends zero-length packets (ZLPs) over Bulk OUT
and uses EP0 to verify receive-handler calls. On hardware, 100 sweeps per
configuration yielded 700/700 PASS on RP2040, 300/700 PASS on RA4M1 before the fix,
and 700/700 PASS on RA4M1 after the fix. All runs recorded zero TIMEOUT, ERROR,
and ABORTED outcomes. [T13](t13/README.md) · [Comparison results and CSV files](t13/README.md#hardware-results)

The Makefile uses the existing protocols, Pico behavior, and host verdict
criteria as-is. It uses the Python 3 standard library, GNU Make, and the
installed Go and TinyGo toolchains. These are the only dependencies.

## Commands

The flash, run, and test commands below operate on hardware. Verify the target
and wiring before explicitly running them. In the last example, replace
`DEVICE_NAME` with the actual device name.

```sh
make help
make check
make build TEST=t0 SCHED=tasks
make build TEST=t1 SCHED=cores
make flash TEST=t0 SCHED=tasks
make run TEST=t0 COUNT=2 HOLD=1s
make test TEST=t1 SCHED=cores COUNT=1000 TIMEOUT=5s INTERVAL=100ms
make test TEST=t1 SCHED=tasks COUNT=0 PORT=/dev/serial/by-id/DEVICE_NAME
```

From another directory, specify the Makefile path, for example
`make -f /home/user/cdctest/Makefile help`.
The helper script always changes to the project root before running a command.
A single Make invocation runs its targets serially. Run hardware targets one
at a time across terminals.
If cache writes are restricted, leave the existing caches in place and use a
command such as `GOCACHE=/tmp/t1-go-cache XDG_CACHE_HOME=/tmp/t1-cache make check`.

| Variable | Default | Purpose |
|---|---|---|
| `TEST` | `t1` | `t0` through `t11` |
| `SCHED` | `tasks` | `tasks` or `cores` for building and flashing the Pico |
| `COUNT` | T0: `1`, others: `100` | Existing `-count` option. Use `0` for an unlimited run. |
| `PORT` | Empty (automatic) | Existing `-port` option, also used to verify the target before flashing |
| `HOLD` | `1s` | T0 `-hold` |
| `TIMEOUT` | `5s` | T1 `-timeout` |
| `INTERVAL` | `100ms` | T1 `-interval` |
| `ENUM_TIMEOUT` | `20` | Re-enumeration deadline after a successful flash, in seconds (maximum 3600) |
| `ARGS` | Empty | Test-specific arguments, for example `ARGS="-frames 32"`. Unsupported or duplicate arguments are rejected. |

`make build` only builds the host executable and UF2. The UF2 goes to
`build/<test>-<scheduler>.uf2`. Rebuilding the same combination replaces that file.
`make check` runs Go builds, `go vet`, and unit tests for all tests, plus unit
tests for the helper script.
T0 currently has no dedicated Go unit tests and reports `[no test files]`.
Pico builds and hardware tests are outside the scope of `make check`.

## Flashing and re-enumeration

`make flash` and `make test` perform these checks.

1. Use sysfs to verify the CDC device with VID:PID `2e8a:000a` and its actual
   character device.
2. Verify that exactly one Pico or BOOTSEL device (`2e8a:000a` / `2e8a:0003`)
   is present across all USB connections. If `PORT` is explicit, verify that
   it matches that device.
3. Run `tinygo flash -target=pico -scheduler=<SCHED> -port=<VERIFIED_PORT> <test>/pico/main.go`
   with the verified port substituted for `<VERIFIED_PORT>`. The host test
   starts only if flashing succeeds without interruption.
4. For `make test`, wait for a CDC port at the same USB location, with the
   same serial number if present and a new USB address. The port must remain
   visible for 300 ms.
5. Pass the actual port to the host program once it has been verified within
   the deadline. A re-enumeration failure also prevents the host from starting.

This minimal setup **requires a CDC port when flashing starts**. Use the
manual BOOTSEL procedure for the individual test when installing firmware
for the first time or flashing a board that is already in BOOTSEL mode.
Board selection, power control, and recovery are manual.
Keep the USB port and board connected in the same configuration throughout
the run.
Without a serial number, USB location and VID/PID alone cannot detect a board
swap. VID/PID are shared across tests. Verify the target against the physical
wiring and USB topology as well.

The re-enumeration check establishes that the port appeared. The existing host
program verifies actual CDC communication. Flashing uses the BOOTSEL transition
solely to install firmware. The Detach/Attach and power tests exercise their
own transitions. Re-enumeration monitoring starts after flashing succeeds and
times out if only the previous USB address is visible. The helper script adds
no time limit to the flash command itself.

## Matching results to configuration

Each build, flash, run, test, or check invocation creates a unique
`<test>/results/<timestamp>-<random-value>/` directory. The two placeholders denote
the timestamp and a random value. Each invocation keeps its own logs.

- `metadata.json` records the run ID, start and end times, elapsed time from
  a monotonic clock, exit code, Go and TinyGo versions, host environment, test
  name, requested target and scheduler, run conditions, source SHA-256, flash
  command and target USB details when applicable, host launch command, and
  CSV path.
- `console.log` records the commands and the child processes' standard
  output and standard error.
- `results.csv` holds the host results when the host is launched, using the
  existing columns and precision.
- `<test>-pc` is the host executable built for that invocation. The check
  target includes executables for both tests.

`make run` records the board's firmware scheduler as **unknown**, including
when `SCHED=cores` is specified or when a separate `make flash` ran first.
The board's firmware target and the TinyGo version used to build it are also
recorded as unknown. The recorded installed tool versions are separate from
the versions used to flash the board.

`make test` records the target, scheduler, and TinyGo version from the flash
command that succeeded in the same invocation. The recorded settings come
from the command alone, without firmware readback.
The requested `SCHED` always goes in `scheduler_requested`. Settings recorded
from flashing go in `firmware`. A successful `cores` build establishes
buildability. Check the LED and communication results for hardware behavior.

The CSV starts with `# Run Environment: <JSON>`, a snapshot of the metadata
immediately before the host starts. Its run ID and CSV path match
`metadata.json`. The JSON file receives the end time and final exit code at
the end of the run, after the CSV snapshot was taken.
Skip comment lines as before, for example with `csv.Reader.Comment = '#'` in Go.

The host reads the metadata file specified by the optional
`CDCTEST_METADATA` environment variable and adds each line as a CSV comment.
Only T0 accepts `CDCTEST_CSV` for the CSV path. T1 uses its existing `-csv`
option. Direct invocations without these environment variables retain their
previous behavior, including existing CLI arguments, communication deadlines,
verdict criteria, and T0's LED shutdown on Ctrl+C.
The helper script forwards SIGINT and SIGTERM to child processes and waits
for the host to finish its shutdown before saving results.

## Implementation validation

- Checked dry runs for all Makefile targets, help invocation from outside
  the project root, and Python syntax.
- Ran `make check` to verify the T0 and T1 Go builds and `go vet`, the five
  existing T1 scenarios, and seven helper-script tests.
- `make build TEST=t0 SCHED=tasks` and `make build TEST=t1 SCHED=cores` succeeded.
- Verified that the Pico source SHA-256 hashes matched before and after the changes.
- Hardware flashing, re-enumeration waiting, CDC and LED operation for each
  scheduler, and LED shutdown at exit were unverified. This validation
  covered only commands that leave the hardware untouched.

## Test matrix and recommended order

The recommended order is T0 → T1 → T2 → T6 → T3 → T4 → T5 → T7 → T8 → T9 → T10 → T11.
Start with a small number of iterations using `tasks` for each case, then
compare with `cores`. Run T5 in `raw` and `serialized` modes separately.
Flashing hardware, switching power, and running long tests require a separate
explicit instruction and target verification.

| ID | Name | Prerequisite or stimulus | Observations required for PASS |
|---|---|---|---|
| [T0](t0/README.md) | USB CDC and LED Operation Check | Verify LED wiring | Visually confirm the LED sequence. The host reports only SENT. |
| [T1](t1/README.md) | USB CDC Baseline Test | Normal connection | Exact PING/PONG within the deadline |
| [T2](t2/README.md) | Payload Boundary Test | Deterministic payloads from 0 to 512 bytes | Length, contents, and CRC32 match for every payload size |
| [T3](t3/README.md) | Burst Transfer Test | Consecutive requests within a bounded window | All sequence numbers, ordering, and the barrier match |
| [T4](t4/README.md) | Full-Duplex Test | Independent senders in both directions | Data, sequence numbers, and receive counts verified in both directions within the deadline |
| [T5](t5/README.md) | Concurrent TX Test | Two to four Pico producers | Frames, sequence numbers, and CRC32 match for each producer |
| [T6](t6/README.md) | Port Reopen Test | Host closes and reopens the port | USB identity and address stay the same and communication succeeds after reopening |
| [T7](t7/README.md) | Idle Detach/Attach Test | Scheduled software transition while idle | Device disappearance, new address, and successful communication after recovery |
| [T8](t8/README.md) | Detach During RX Test | Scheduled transition while the host is sending | RX stimulus confirmed, integrity outside the transition window verified, and communication recovered |
| [T9](t9/README.md) | Detach During TX Test | Scheduled transition while the Pico is sending | TX stimulus confirmed, worker resumes, and bidirectional communication succeeds after recovery |
| [T10](t10/README.md) | Multicore Detach Race Test | Bidirectional communication plus a scheduler workload | Transition, worker resumption, and recovery. Reproducing the exact SE0 race requires separate SWD work. |
| [T11](t11/README.md) | USB Power Cycle Test | Explicit verification of a dedicated hub and port and physical VBUS switching | Device disappearance, re-enumeration, and successful communication after recovery. Unverified configurations are SKIPPED. |

T2 and later use a binary frame protocol. T1 uses ASCII PING/PONG.
Flash the correct firmware for each test. T0 and T1 retain their existing
code, protocols, and verdict criteria. Each new case builds from its own
Go source and is independent of any shared test framework.

```sh
make test TEST=t2 SCHED=tasks COUNT=2
make test TEST=t3 SCHED=cores COUNT=2 INTERVAL=0 ARGS="-burst 32 -window 4 -request-interval 0"
make test TEST=t4 SCHED=cores COUNT=2 ARGS="-frames 32"
make test TEST=t5 SCHED=cores COUNT=2 ARGS="-frames 32 -producers 4 -mode raw"
make test TEST=t5 SCHED=cores COUNT=2 ARGS="-frames 32 -producers 4 -mode serialized"
make test TEST=t10 SCHED=cores COUNT=2 ARGS="-offsets 20ms,50ms,100ms -off 750ms -reconnect 15s"
```

T2 and later reject unsupported Make variables such as `HOLD` and unsupported
`ARGS`. See each case's `-h` output and README for supported parameters.
Direct invocations also create metadata, console logs, and CSV results in
`<test>/results/<run-id>/`. Direct invocations and `make run` record an unknown
firmware scheduler. SKIPPED and ABORTED outcomes are excluded from the failure
rate denominator. `Completed Iterations` counts all recorded outcomes
(PASS, FAIL, TIMEOUT, ABORTED, and SKIPPED).

## Investigation limits

The GP28 heartbeat only confirms that the heartbeat itself is running. Assess
USB and the other core separately.
TinyGo USB Write has no cancellation API. Use the host deadline to observe
the failure and stop the test. If the Pico is unresponsive, save the logs
and LED and SWD observations before recovering manually with BOOTSEL.
The T9 and T10 builds produced LLVM reserved-register/clobber warnings.
The builds succeeded, and the cause of the warnings, their effect, and safe,
correct operation on hardware remain unverified.
The installed RP2040 E5 workaround temporarily reconfigures GP15. During
enumeration, use evidence beyond the GP15 LED to verify TX activity.
Confirming the exact SE0 race from PR #6085 / Issue #6253 requires more
evidence than a T10 timeout or a Detach/Attach transition alone. See the T10
README for detailed limitations and the SWD procedure.

## T11 physical power prerequisites

T11 requires an explicitly selected hub and port. The
`t11/power-config.example.json` template is intentionally invalid.
T11 reports SKIPPED unless a verification receipt records a physical VBUS
measurement on the exact port of a dedicated external hub and confirms that
other devices and the network are unaffected.
T11 rejects root hubs and known Raspberry Pi hubs with shared power.
The only supported power operation is `uhubctl -e` for the verified port.
Automatic actions on other hubs, force mode, whole-hub operations, and
logical Detach as a substitute are outside the scope of the test.
See the T11 README for the required checks, configuration steps, and limitations.
This validation included zero physical power switches.

The new cases use exit codes 0 for completion, 1 for FAIL/TIMEOUT, 2 for an
argument or logging error, 77 for SKIPPED, and 130 for interruption.
Make reports a nonzero child exit status as an error. Use the host exit code
in the CSV, console, or metadata to distinguish SKIPPED from FAIL.
T0 and T1 use their existing exit behavior.

## T2–T11 implementation validation

See the results, reviews by phase, and outstanding checks in
[VALIDATION.md](VALIDATION.md).
All 96 new Go tests, the five existing T1 scenarios, and 10 management-script
tests passed. All 20 `tasks` and `cores` configurations for T2–T11 were built
serially. Matching source hashes confirmed that T0 and T1 source files were
unchanged.
Hardware flashing, power switching, communication and LED checks, and long
runs were outside the scope of this validation.
