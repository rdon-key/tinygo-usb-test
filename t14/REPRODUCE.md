# Build, flash, and run T14

Use a Linux test host with Go 1.22 or newer, a C compiler, `pkg-config`,
libusb 1.0 development headers, and `lsusb`. The flash helpers also use
`findmnt` and `lsblk` for Pico boards or `udevadm` and Arduino `bossac` for
UNO R4 WiFi.

Use TinyGo 0.44.0 for Pico and Pico 2. For UNO R4 WiFi, use a TinyGo build
with RA4M1 USB device support. TinyGo 0.44.0 lacks the required support for
that target. The reference TinyGo source revision for UNO R4 WiFi is
`095f1b2afc177c9bdf6dcab79e326390b7f7f300`. Put `go` and the selected
`tinygo` on the firmware build machine's `PATH` and record their versions
for comparisons.

## Build a fresh local bundle

Run from the repository root in Bash. Select one `target` from the table
before running the commands.

| Board | `target` | Firmware filename |
| --- | --- | --- |
| Raspberry Pi Pico | `pico` | `t14-pico.uf2` |
| Raspberry Pi Pico 2 | `pico2` | `t14-pico2.uf2` |
| Arduino UNO R4 WiFi | `arduino-uno-r4-wifi` | `t14-ra4m1.bin` |

```bash
(
    set -euo pipefail
    target=pico
    case "$target" in
        pico) firmware=t14-pico.uf2 ;;
        pico2) firmware=t14-pico2.uf2 ;;
        arduino-uno-r4-wifi) firmware=t14-ra4m1.bin ;;
        *) exit 2 ;;
    esac

    mkdir -p build
    bundle=$(mktemp -d "$PWD/build/t14.XXXXXXXX")
    printf 'Bundle: %s\n' "$bundle"
    cd t14
    tinygo version
    tinygo build -target="$target" -serial=usb -scheduler=tasks -o "$bundle/$firmware" ./firmware
    cp -r go.mod internal pc setup-pi.sh flash-test-*.sh "$bundle/"
    cd "$bundle"
    sha256sum "$firmware" > SHA256SUMS
)
```

## Build the Linux host program

If you built the firmware on a separate machine, copy the entire bundle to a
new directory on the Linux test host. Change into the bundle directory on
Linux and run:

```bash
bash setup-pi.sh --build-only
```

The script verifies the firmware checksum, builds `t14-pc` with cgo and
libusb, and writes a host build log and `SHA256SUMS.host`.

## Flash and check the baseline

In the bundle directory, connect only one board under test. The firmware
enumerates as `cafe:5a14` on every board. Verify the physical board and its
bootloader before writing firmware. The flash script waits for runtime
enumeration and then runs the host test.

**Pico or Pico 2.** Enter BOOTSEL and use
`lsblk -o NAME,LABEL,MOUNTPOINTS` and `INFO_UF2.TXT` to verify the board and
mountpoint. Run the matching command, replacing the example path with the
verified mountpoint.

```bash
bash flash-test-pico.sh  --mount /path/to/RPI-RP2 -mode baseline -count 1
bash flash-test-pico2.sh --mount /path/to/RP2350  -mode baseline -count 1
```

**UNO R4 WiFi.** Double-tap RESET, inspect the USB and serial listings, and
verify the bootloader port. Obtain the Arduino version `1.9.1-arduino7` of
`bossac` for your Linux host. If it was distributed as `bossac`, name the
executable `bossac-1.9.1-arduino7` when placing it in your tools directory.
The script checks the port's USB identifiers and probes it with `bossac -U -i`
before writing. Set `port` and `bossac` to the paths you verified.

```bash
lsusb -d 2341:1002
ls -l /dev/serial/by-id/
bash flash-test-ra4m1.sh --flash "$port" "$bossac" -mode baseline -count 1
```

Run the flash helpers as the ordinary Linux user. If the runtime USB node
requires privileges and you already have non-interactive sudo access, set
`T14_SUDO=1` for the flash helper to elevate only the host test. A direct host
invocation can use `sudo -- ./t14-pc` with the same arguments.

## Run the comparison modes

Start each mode from fresh runtime enumeration by rebooting the same board.
Check `lsusb -d cafe:5a14` before each run. The host selects by USB ID and
then checks the descriptors and product string. Supply both `-bus` and
`-address` as decimal numbers without leading zeros if you need to select a
verified USB device explicitly. USB addresses can change after a reboot.

```bash
./t14-pc -mode baseline -count 1
./t14-pc -mode same     -count 1
./t14-pc -mode cycle    -count 1
./t14-pc -mode reset    -count 1
```

Reboot between the commands. Start with one iteration per mode. Use
`-count 2` or higher (up to 100) to check repeated transitions within one run.
`-timeout-ms` sets the transfer timeout (1–5000 ms, default 1000 ms). A
separate 20-second host watchdog bounds the wait for an operation to return.

Use the console verdict and the operation rows in the CSV to identify the
first failing stage: configuration change, configuration readback, or
endpoint transfer. The cycle test checks configuration 0 through EP0. The
reset test measures after Linux restores the configuration. Each CSV is local
run output and can include device addresses and operator-supplied metadata.
