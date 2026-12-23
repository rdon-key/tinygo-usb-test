# T15 USB Configuration Failure Recovery

## Overview

T15 checks how TinyGo handles a data-pipe release failure during USB
`SET_CONFIGURATION(1)`. Each trial verifies that the failed request stalls
endpoint zero (EP0), clears the configuration, and leaves EP0 responsive.
The trial then checks CDC ACM data transfer after two recovery paths: retrying
`SET_CONFIGURATION(1)` and issuing a USB bus reset after a second injection.

## Supported Hardware

Arduino UNO R4 WiFi (Renesas RA4M1). The test firmware enumerates as
`cafe:5a15` with the product string `T15 CDC Recovery`.

## Requirements

- A TinyGo compiler and matching source tree for the revision under test,
  with the Go toolchain and target support files required by that revision.
  The target must support `arduino-uno-r4-wifi` with `-serial=usb`. T15 uses
  TinyGo's internal `machine` symbols for the endpoint deinitialization hook,
  RA4M1 pipe stop, SETUP handler table, and configuration state. Those symbols
  must be available with the names and types declared in
  [the test firmware](firmware/main.go).
- A Linux host with Python 3.7 or newer, PyUSB, the libusb 1.0 backend, and
  `lsusb` (from usbutils). The host needs access to the USB device to claim
  both CDC interfaces and issue a USB port reset.
- A USB data cable. For the manual flash procedure below, use Arduino's
  `bossac` with UNO R4 WiFi support and `udevadm` to identify the bootloader
  serial port.

## Fault Injection

The test firmware uses `//go:linkname` to access TinyGo's internal USB
symbols. At startup it briefly detaches USB, saves the existing endpoint
deinitialization hook, installs a vendor request handler in SETUP slot 2,
and reattaches. The CDC SETUP handler remains in slot 0. This requires no
changes to the TinyGo source tree.

The vendor arm request writes sentinel values to two software variables
(`usbSetInterface=7` and `isEndpointHalt=true`) and installs a one-shot hook.
On the next `SET_CONFIGURATION(1)`, the hook restores the original handler
and calls the real RA4M1 `usbStopDataPipes()` routine. That routine sets the
data pipes to NAK and waits for PBUSY to clear. A valid injection requires
that stop to succeed. The hook then returns a synthetic release failure
before the normal FIFO deselection and pipe cleanup steps.

A vendor IN request on EP0 reads the injection count, configuration,
interface and halt bookkeeping, endpoint readiness, arm state, pipe-stop
result, and whether endpoint readiness had already been cleared when the
hook ran. Standard USB requests independently check the configuration and
EP0 response.

## Test Cases

The host sends `SET_CONFIGURATION(1)` directly to EP0 as a control transfer.
For each CDC echo check, it sends two distinct 16-byte payloads on bulk OUT
`0x02` and checks each reply byte-for-byte on bulk IN `0x82`.

| ID | Test and observation | PASS criteria |
| --- | --- | --- |
| F1 | Read `GET_CONFIGURATION` and the diagnostic state, then check CDC echo. | Both configuration readings are 1. The interface and halt variables are clear, the endpoints are ready, and the injection is disarmed. Both echoes match. |
| F2 | Arm the fault, check the diagnostic state, and send `SET_CONFIGURATION(1)`. | Arming sets both sentinels and leaves the configuration, readiness, and injection count unchanged. The request stalls (libusb `LIBUSB_ERROR_PIPE`, -9). The injection count increases by one, the fault disarms, endpoint readiness was cleared before the hook and remains clear, and the RA4M1 pipe stop succeeds. |
| F3 | Read standard `GET_CONFIGURATION` after the stall. | The one-byte reply is 0 and agrees with the diagnostic snapshot from F2. |
| F4 | Read `usbSetInterface` from the diagnostic snapshot after the stall. | The value is 0. |
| F5 | Read `isEndpointHalt` from the same snapshot. | The value is false. |
| F6 | Request the standard device descriptor on EP0. | The reply is an 18-byte device descriptor with the T15 VID/PID and one configuration. |
| F7 | Retry the same `SET_CONFIGURATION(1)` request. | The request succeeds, both configuration readings are 1, the endpoints are ready, the fault is disarmed, and the injection count is unchanged. |
| F8 | Check CDC echo after the retry. | Both echoes match. |
| F9 | Repeat the F2 injection and stall checks, then issue a USB bus reset through PyUSB and rediscover the board at the same bus and physical port chain. | The second injection meets the F2 criteria. After the reset, Linux restores configuration 1, both configuration readings are 1, the interface and halt variables are clear, the endpoints are ready, the fault is disarmed, and the injection count is retained. The host can reclaim both CDC interfaces. |
| F10 | Check CDC echo after the bus reset. | Both echoes match. |

Control and bulk transfers use a 1.5-second timeout. The runner allows up to
5 seconds to rediscover the board after a bus reset. F9 uses a USB port reset
through libusb. [libusb device handling documentation](https://libusb.sourceforge.io/api-1.0/group__libusb__dev.html)

## Build and Flash

1. From the repository root, enter `t15` and build with the TinyGo executable
   for the revision under test. For a source checkout, set `TINYGOROOT` to the
   matching source tree if the executable needs it. Record the release tag or
   source revision that identifies the firmware for the host runner.

   ```sh
   cd t15
   build_dir=$(mktemp -d)
   tinygo version
   tinygo build -target=arduino-uno-r4-wifi -serial=usb -scheduler=tasks \
     -o "$build_dir/t15.bin" ./firmware
   ```

2. On the Linux host, press RESET twice to enter the Arduino bootloader.
   Use `lsusb -d 2341:1002` and `udevadm info -q property -n /dev/ttyACM0`
   to identify its serial port. Replace `/dev/ttyACM0` with the actual
   bootloader port. Set `firmware` to the binary built above or its copy on
   the Linux host. Run the write command only after the probe succeeds on
   the intended board.

   ```sh
   port=/dev/ttyACM0
   firmware="$build_dir/t15.bin"
   timeout 10s bossac --port="$port" -U -i &&
   timeout 60s bossac --port="$port" -U -e -w "$firmware" -R
   lsusb -d cafe:5a15
   ```

   Confirm that the T15 device appears after flashing before running the test.

## Running the Tests

Run these commands from `t15` on the Linux host. Set `revision` to the
release tag or source revision of the flashed firmware. The runner records
this label in the CSV and uses the same assertions for every revision.

```sh
revision='YOUR_TINYGO_REVISION'
python3 pc/run.py --revision "$revision" --count 1
python3 pc/run.py --revision "$revision" --count 100 --out ./results/repeated
```

`--count` accepts a positive integer and defaults to 1. With one T15 board
connected, the runner selects it automatically. With multiple T15 boards,
use `lsusb` and `lsusb -t` to identify the intended USB bus and physical port
chain, then supply both options. For example, for port 2 on a hub connected
to port 1 of bus 1:

```sh
python3 pc/run.py --revision "$revision" --bus 1 --ports 1.2
```

Close any serial monitor before running the test. The runner temporarily
detaches active kernel drivers from the CDC interfaces. Run with permission
to access the selected USB device, detach its drivers, and reset its port.
If the current account lacks those permissions, use `sudo python3` with
PyUSB available to that interpreter.

## Results and Exit Codes

Each run creates a new timestamped CSV in `t15/results/` by default.
Use `--out` to choose another output directory. The CSV has one row per
recorded trial with columns `revision`, `bus`, `ports`, `iteration`, `start`,
`end`, `elapsed_s`, `outcome`, and `F1` through `F10`. Timestamps use the
host time zone, and elapsed time is measured in seconds. Each test-case
column contains its verdict and observation or error when available.

| Outcome | Meaning |
| --- | --- |
| PASS | All ten checks in the trial passed. |
| FAIL | An assertion or USB operation failed. If the only failures are mismatches recorded in F3–F5, the runner still attempts F6–F10 and the remaining trials. A transfer error or failed prerequisite stops the run. |
| TIMEOUT | A USB transfer or post-reset rediscovery timed out. The runner records the active trial and stops. |
| ABORTED | Ctrl+C or SIGTERM interrupted an active trial. The runner records it and stops. If interruption occurs outside a trial, the run is aborted and has no extra trial row. |
| SKIP | A test case was not reached in a recorded trial. SKIP appears only in the F1–F10 columns. |

| Exit code | Meaning |
| --- | --- |
| `0` | All requested trials passed with no run error. |
| `1` | A trial failed or timed out, or a setup, output, or cleanup error prevented a successful run. |
| `2` | Invalid command-line arguments. |
| `130` | The run was interrupted. |

The final summary reports completed trials as PASS + FAIL + TIMEOUT and the
failure rate as (FAIL + TIMEOUT) / completed trials. Keep CSVs, binaries,
logs, and other generated output out of version control.

## Limitations

- The fault injection depends on RA4M1 USB internals.
- The test requires the real pipe-stop routine to succeed. It does not
  reproduce a hardware PBUSY timeout.
- Writes to the interface and halt bookkeeping variables are test sentinels.
  They do not change an actual USB alternate setting or halt a hardware
  endpoint.
- The assertions cover USB configuration state after a release failure and
  recovery by retry or bus reset. They do not require `GET_INTERFACE` or
  endpoint `GET_STATUS` to succeed while the device is unconfigured.
