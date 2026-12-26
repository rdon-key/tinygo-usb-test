# T13 — Bulk OUT ZLP Reception

Use libusb on a Raspberry Pi to send Full-Speed Bulk OUT transfers and read
the receive-handler log over EP0. TinyGo should invoke the handler once per
packet, including each zero-length packet (ZLP). A trial passes when all
transfers complete at the requested lengths and the EP0 log matches the
expected callback count and ordered lengths. Every trial must pass for the
run to pass.

## Test patterns

| Case | Bulk OUT request lengths (B) | Expected callbacks | Expected receive lengths (B, in order) |
| --- | --- | ---: | --- |
| 1 | 1 | 1 | `[1]` |
| 2 | 63 | 1 | `[63]` |
| 3 | 64 | 1 | `[64]` |
| 4 | 0 | 1 | `[0]` |
| 5 | 64 → 0 | 2 | `[64 0]` |
| 6 | 0 → 0 | 2 | `[0 0]` |
| 7 | 0 → 1 | 2 | `[0 1]` |

Each 0 B transfer is a separate `libusb_bulk_transfer` call with length zero.
Automatic ZLP appending is disabled. The host issues successive transfers as
soon as the previous one completes and reads the EP0 log after the sequence.
[libusb ZLP behavior](https://libusb.sourceforge.io/api-1.0/libusb_caveats.html#zlp)

## Build, flash, and run

Use a Raspberry Pi Pico (RP2040) or Arduino UNO R4 WiFi (RA4M1).
The Linux host requires Go 1.20 or newer, a C compiler, `pkg-config`,
libusb 1.0 development headers, and access to USB device `cafe:5a13`.
The Pico firmware uses `-serial=none`. The UNO R4 WiFi firmware needs a
TinyGo build with RA4M1 USB device support. The original comparison used
TinyGo revision `9065448c`.

From the repository root, build the firmware for the selected board.

```sh
(cd t13 && tinygo build -target=pico -serial=none -scheduler=tasks -o t13-pico.uf2 ./firmware)
(cd t13 && tinygo build -target=arduino-uno-r4-wifi -serial=usb -scheduler=tasks -o t13-ra4m1.bin ./firmware)
```

If the firmware build machine is separate, copy the firmware into `t13/`
in the Linux host's checkout. Then build the host on Linux.

```sh
cd t13
bash setup-pi.sh --build-only
```

The flash helpers require `lsusb`. The Pico helper also uses `findmnt`
and `lsblk`. Enter BOOTSEL on the verified Pico and set `MOUNT` to the
actual `RPI-RP2` mountpoint.

```sh
lsblk -o NAME,LABEL,MOUNTPOINTS
bash flash-test-pi.sh --mount "$MOUNT" --count 1
```

For UNO R4 WiFi, double-tap RESET and verify the bootloader serial port.
Set `PORT` to that port and `BOSSAC` to the path of Arduino
`bossac` version `1.9.1-arduino7`. The script uses `udevadm` to verify
the port and asks the bootloader for device information before writing.

```sh
lsusb -d 2341:1002
ls -l /dev/serial/by-id/
bash flash-test-ra4m1.sh --flash --port "$PORT" --bossac "$BOSSAC" --count 1
```

Connect only the board under test. Flash as a user who can write to the
BOOTSEL volume or bootloader port. If the user can flash but cannot access
the runtime USB node, use the provided [udev rule](72-cdctest-t13.rules)
with your system's USB access policy or pass `--sudo` to elevate just the
host test.

Both boards enumerate as `cafe:5a13`. With T13 already flashed, run
`./t13-pc -count 100 -out results` from `t13/`. One sweep includes all
seven patterns. Use `-count 0` to continue until interrupted. Each run
writes a new CSV. GP28 on Pico and the built-in LED on UNO R4 WiFi toggle
every 500 ms as the heartbeat. Verify polarity and the current-limiting
resistor for an external LED.

## Verdict

A short Bulk OUT transfer or an invalid or mismatched receive log is
`FAIL`. A transfer deadline is `TIMEOUT`, another libusb or host error is
`ERROR`, and an interrupted trial is `ABORTED`. Bulk OUT transfers allow
2 seconds each and EP0 requests allow 5 seconds each. An observed callback
mismatch is recorded and the sweep continues. The full run passes when
all trials pass.

## Hardware results

Each row covers 100 sweeps. The RA4M1 runs used the same host binary and
TinyGo revision `9065448c`. The fixed firmware removed `n > 0 &&` from the
callback condition in `usbReceive()`.

| Hardware | PASS / trials | FAIL | TIMEOUT | ERROR | ABORTED | CSV |
| --- | ---: | ---: | ---: | ---: | ---: | --- |
| RP2040 (Pico) | 700/700 | 0 | 0 | 0 | 0 | [RP2040](https://github.com/rdon-key/tinygo-usb-test/blob/fbd5ebe9c58a279a851429b01d305566a36e81f7/t13/evidence/t13-rp2040-100-sweeps-20261215.csv) |
| RA4M1 before the fix | 300/700 | 400 | 0 | 0 | 0 | [Before](https://github.com/rdon-key/tinygo-usb-test/blob/fbd5ebe9c58a279a851429b01d305566a36e81f7/t13/evidence/t13-ra4m1-before-fix-100-sweeps-20261216.csv) |
| RA4M1 after the fix | 700/700 | 0 | 0 | 0 | 0 | [After](https://github.com/rdon-key/tinygo-usb-test/blob/fbd5ebe9c58a279a851429b01d305566a36e81f7/t13/evidence/t13-ra4m1-after-fix-100-sweeps-20261216.csv) |

All RA4M1 Bulk OUT transfers completed at the requested lengths in both runs.
Before the fix, the EP0 log lacked ZLP callbacks in cases 4–7, with 100 failures
per case. After the fix, callback counts and ordered receive lengths matched
in every trial.
