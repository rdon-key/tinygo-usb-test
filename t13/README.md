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

From the repository root in Windows PowerShell, build and transfer the bundle
for your board. Replace the example Pi IP address and SSH user.

```powershell
.\t13\build-transfer.ps1 -PiHost 192.0.2.52 -PiUser user
.\t13\build-transfer.ps1 -Target arduino-uno-r4-wifi -PiHost 192.0.2.52 -PiUser user
```

On the Pi, run the commands for your board from the transferred bundle
directory. The mount and port below are examples. Verify the actual BOOTSEL
mount for the Pico or the bootloader port for the UNO R4 WiFi. Prerequisites,
bootloader steps, and USB permissions are covered in the
[setup and investigation notes](SETUP-AND-NOTES.md).

**RP2040 (Pico)**

```sh
bash setup-pi.sh --build-only
lsblk -o NAME,LABEL,MOUNTPOINTS
bash flash-test-pi.sh --mount /media/user/RPI-RP2 --count 1
bash flash-test-pi.sh --test-only --count 100
```

**RA4M1 (Arduino UNO R4 WiFi)**

```sh
bash setup-pi.sh --build-only
bash setup-pi.sh --ra4m1-tools
ls -l /dev/serial/by-id/
bash flash-test-ra4m1.sh --check --port /dev/ttyACM0
bash flash-test-ra4m1.sh --flash --port /dev/ttyACM0 --count 1
```

`--count 1` runs all seven patterns once. Use `--count 100` for 100 sweeps
(700 trials). The scripts save a separate CSV for each run in the bundle's
`results/` directory.

## Hardware results

Each row covers 100 sweeps. The RA4M1 runs used the same host binary and
TinyGo revision `9065448c`. The fixed firmware removed `n > 0 &&` from the
callback condition in `usbReceive()`.

| Hardware | PASS / trials | FAIL | TIMEOUT | ERROR | ABORTED | CSV |
| --- | ---: | ---: | ---: | ---: | ---: | --- |
| RP2040 (Pico) | 700/700 | 0 | 0 | 0 | 0 | [RP2040](evidence/t13-rp2040-100-sweeps-20261215.csv) |
| RA4M1 before the fix | 300/700 | 400 | 0 | 0 | 0 | [Before](evidence/t13-ra4m1-before-fix-100-sweeps-20261216.csv) |
| RA4M1 after the fix | 700/700 | 0 | 0 | 0 | 0 | [After](evidence/t13-ra4m1-after-fix-100-sweeps-20261216.csv) |

All RA4M1 Bulk OUT transfers completed at the requested lengths in both runs.
Before the fix, the EP0 log lacked ZLP callbacks in cases 4–7, with 100 failures
per case. After the fix, callback counts and ordered receive lengths matched
in every trial.
