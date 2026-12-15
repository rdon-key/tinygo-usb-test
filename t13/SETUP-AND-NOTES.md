# T13 Setup and Investigation Notes

The [T13 README](README.md) lists the seven Bulk OUT patterns, quick-start
commands, and hardware results.

## Windows build and transfer

Run the build commands from the repository root in Windows PowerShell. The
Windows machine needs TinyGo `0.46.0-dev` and OpenSSH's `ssh.exe` and
`scp.exe`. The script defaults to `build/tinygo.exe` in a sibling TinyGo
checkout. For a different location, specify `-TinyGo C:\path\to\tinygo.exe`.

Replace `192.0.2.52` and `user` in the examples with the Pi's actual IP
address and SSH username. When checking the host key on first connection,
compare it with the output of `ssh-keygen -lf /etc/ssh/ssh_host_ed25519_key.pub`
on the Pi. If the verified key is stored in a separate known_hosts file,
pass that file with `-KnownHosts`. The environment variables `PI_HOST` and
`PI_USER` can supply `-PiHost` and `-PiUser`. Use `-BuildOnly` to create the
bundle locally.

The Pico build uses `-target=pico -serial=none -scheduler=tasks`. The bundle
contains the UF2, Go host source, Pi scripts, TinyGo version, and UF2 SHA-256.
The SCP destination is `~/cdctest/t13-runs/t13-日時-ID/`. Here and in the
commands below, `日時-ID` represents the timestamp and ID. The script prints
the actual remote directory and runs `sha256sum -c SHA256SUMS` on the Pi after
the transfer.

To transfer the bundle separately, run the following from the Windows
`build` directory. Substitute the actual bundle name for `t13-日時-ID`.

```powershell
ssh user@192.0.2.52 'mkdir -p cdctest/t13-runs'
scp -r ./t13-日時-ID user@192.0.2.52:cdctest/t13-runs/
```

For RA4M1, `-Target arduino-uno-r4-wifi` uses
`-serial=usb -scheduler=tasks`, builds `t13-ra4m1.bin`, and transfers it to
`~/cdctest/t13-runs/t13-ra4m1-日時-ID/`.

## Raspberry Pi dependencies

Use Go 1.20 or later on Raspberry Pi OS or Debian. The setup script prefers
a supported version in `PATH` or at `/usr/local/go/bin/go`. If neither
location has a supported version and APT provides a suitable `golang-go`,
the script installs it during setup.

For an official Go distribution, check `dpkg --print-architecture`. Choose
Linux ARM64 for a 64-bit OS (`arm64`) or Linux ARM for a 32-bit OS
(`armhf`). Verify the SHA-256 against the download page before installing.
[Go downloads](https://go.dev/dl/) · [Go installation guide](https://go.dev/doc/install)

Debian Trixie's standard `golang-go` meets the requirement. Bookworm's
standard package provides Go 1.19. On Bookworm, use a suitable existing Go
installation or the official distribution.
[Debian Go packages](https://packages.debian.org/search?keywords=golang-go)

```sh
cd ~/cdctest/t13-runs/t13-日時-ID
bash setup-pi.sh
```

`setup-pi.sh` installs `build-essential`, `pkg-config`,
`libusb-1.0-0-dev`, `usbutils`, `util-linux`, and `udev` with APT. It then
runs the unit tests with Go and cgo, builds the native Linux `./t13-pc`
executable, and configures USB permissions. To rebuild only, use
`bash setup-pi.sh --build-only`. To configure permissions only, use
`bash setup-pi.sh --usb-only`. The Pi host build and test require only its
native toolchain and libraries.

### USB permissions and result ownership

Run setup as the ordinary user who will run the test. The script invokes
`sudo` for administrative steps. The udev rule
`/etc/udev/rules.d/72-cdctest-t13.rules` sets ownership to `root:plugdev`
and mode to `0660` only for USB device nodes matching `CAFE:5A13`. Setup
also applies the rule to an already connected device with that USB ID. If
the user was just added to `plugdev`, reconnect over SSH or log in again
and verify membership with `id -nG`.

Rerunning permission setup returns root-owned `t13-*.csv` files and
root-owned result directories to the user running setup. It covers the
bundle's `results/` and `results-sudo/` directories and `t13/results/`,
the default location when invoking the host directly. The ownership of a
root-only parent `t13/` directory is also restored. To apply this repair
to an older bundle, run the current permission setup in that bundle.

If libusb reports `LIBUSB_ERROR_ACCESS`, use the bus and device numbers
from `lsusb` to find `/dev/bus/usb/BBB/DDD`. Verify that it has owner and
group `root:plugdev`, mode `0660`, and that the current session belongs to
`plugdev`.

## RP2040 flashing and run details

Connect only the Pico under test. Hold BOOTSEL while connecting the USB
data cable to the Pi, and use `lsblk` to confirm the actual mountpoint of
the automounted `RPI-RP2` volume. Pass that mountpoint to `--mount`.

The flash script verifies the UF2 SHA-256, the BOOTSEL board ID, and the
mount before writing. It waits for the BOOTSEL volume to unmount and
for `CAFE:5A13` to enumerate before starting the test. If this UF2 is
already installed, rerun one sweep with
`bash flash-test-pi.sh --test-only --count 1`.

As an ordinary user, verify and run the installed T13 firmware for 100 sweeps.

```sh
id -nG
lsusb -d cafe:5a13
bash flash-test-pi.sh --test-only --count 100
```

Set `--count` to the number of sweeps, with seven trials per sweep, or
use `0` to continue until Ctrl+C. The script prints the path to the
separate CSV written to `results/` at the end of each run.
In the CSV, `callback_count=0` and `received=[]` record a measured
zero callback count. Both fields are blank when the trial could not
retrieve the receive log.

GP28 toggles every 500 ms as the heartbeat. Verify polarity and the
current-limiting resistor when using an external LED. GP14, GP15, GP26,
and GP27 are unused.

## RA4M1 flashing and bootloader investigation

TinyGo's RA4M1 USB driver requires `serial.usb`. In this configuration,
P4_08 routes USB-C to the RA4M1. At startup, T13 disconnects USB, waits
250 ms, registers the shared Vendor Specific descriptor, and reconnects.
The UNO's built-in L LED (D13) toggles every 500 ms as the heartbeat.

On the Pi, reuse the existing Go and libusb setup and the udev rule for
`CAFE:5A13`. `setup-pi.sh --ra4m1-tools` downloads Arduino's official
`bossac 1.9.1-arduino7`, verifies the distributor's SHA-256, and places
it in the bundle's `tools/` directory. This is the build specified by
ArduinoCore-renesas. Debian's `bossa-cli 1.9.1` is a separate build. The
USB upload uses Arduino's `-U -e -w ... -R` options. All Pi-side steps use
the native host executable and BOSSA tooling.
[Arduino package index](https://downloads.arduino.cc/packages/package_index.json) ·
[ArduinoCore-renesas upload configuration](https://raw.githubusercontent.com/arduino/ArduinoCore-renesas/main/platform.txt)

```sh
cd ~/cdctest/t13-runs/t13-ra4m1-日時-ID
bash setup-pi.sh --build-only
bash setup-pi.sh --ra4m1-tools
vcgencmd get_throttled
lsusb
ls -l /dev/serial/by-id/
```

Press RESET twice quickly to enter the UNO bootloader. On the Pi used on
2026-12-16, setting 1200 bps and lowering DTR also entered the bootloader.
The following values were observed with `lsusb` and the serial device nodes.

| State | USB ID / bus and device | Name under `/dev/serial/by-id/` | Device and permissions |
| --- | --- | --- | --- |
| Before the transition | `2341:1002` / 001 and 009 | `usb-Arduino_UNO_R4_WiFi-if00` | `/dev/ttyACM0`, `root:dialout`, `0660` |
| After the transition | `2341:1002` / 001 and 010 | `usb-Arduino_UNO_WiFi_R4_CMSIS-DAP_80456B7E569C-if01` | `/dev/ttyACM0`, `root:plugdev`, `0660` (with ACL) |

The account `user` belonged to both `dialout` and `plugdev`.
`bossac -i` succeeded after the transition as that ordinary user.
The DTR operation returned `EPIPE`. Subsequent enumeration and the
bootloader response confirmed the transition. The reported version was
Arduino SAM-BA extended 2.0. The Renesas bootloader returns the fixed
string `nRF52840-QIAA` for BOSSA compatibility.
[Renesas bootloader identification response](https://github.com/arduino/arduino-renesas-bootloader/blob/main/src/bossa.c#L211-L223)

The ESP32-S3 bridge can also present `2341:1002`. Use the observed serial
path and bootloader response to confirm the bootloader state. Arduino also
defines `2341:006D` for native USB. Re-enumeration can change the
`ttyACM` number, so use the path verified at the time of flashing.
Once settled, the test firmware exposes only the `CAFE:5A13` Vendor
Specific interface. The test communicates over libusb without a serial
port.
[Arduino reset procedure](https://support.arduino.cc/hc/en-us/articles/5779192727068-Reset-your-board) ·
[UNO R4 WiFi USB IDs](https://raw.githubusercontent.com/arduino/ArduinoCore-renesas/main/boards.txt)

On the Pi, `get_throttled` returned `0x50005`. Bits 0 and 2 indicated
current undervoltage and throttling, respectively. Bits 16 and 18
recorded that those conditions had occurred. Recheck the Pi power status
before flashing.
[Raspberry Pi bit definitions](https://www.raspberrypi.com/documentation/computers/os.html#get_throttled)

`--check` verifies the connection target, firmware SHA-256, and serial
permissions, then queries the bootloader with `bossac -i`. `--flash`
verifies the target, erases, writes, and resets it, then runs one sweep
with the existing host after `CAFE:5A13` enumerates when invoked with
`--count 1`. The CSV goes in the bundle's `results/` directory.

## Verdicts and timing

- **PASS** means all Bulk OUT transfers completed at the requested lengths
  and the EP0 callback count and ordered receive lengths matched.
- **FAIL** means a short Bulk OUT transfer, an invalid receive log, or a
  mismatch in callback count, receive length, or order. If a valid log
  contains a mismatch, the host records it in the CSV and continues.
- **TIMEOUT** means a Bulk OUT or EP0 transfer exceeded the deadline passed
  to libusb.
- **ERROR** means another libusb or host error. Transfer and protocol
  errors end the trial sequence.
- **ABORTED** means Ctrl+C or SIGTERM interrupted the trial before completion.

The run passes only when all trials pass. Each Bulk OUT transfer has a
2-second deadline, and each EP0 request has a 5-second deadline. An
interrupt is handled after the current synchronous transfer completes or
times out.

## Hardware run details and CSV checksums

The RP2040 run started at 2026-12-15 23:45:08 JST on the Raspberry Pi as
an ordinary user. All 700 trials passed, with 100 trials per pattern and
zero FAIL, TIMEOUT, ERROR, or ABORTED outcomes. The run took 1.371 seconds.
The host was Linux ARM64 with Go 1.27.4 and libusb 1.0.28. USB device
`CAFE:5A13` had ownership `root:plugdev` and mode `0660`. The saved CSV's
SHA-256 matched the original on the Pi.
[RP2040 results CSV](evidence/t13-rp2040-100-sweeps-20261215.csv)

```text
f10a0de52b149e023893755221e1144b72593ab2dc23af3ecd250f41ce8642ed
```

The Arduino UNO R4 WiFi runs started at 2026-12-16 00:19:58 JST before the
fix and 00:34:16 JST after it. Each ran 100 sweeps, with 100 trials per
pattern. The baseline build used TinyGo `9065448c`. The fixed build used
the same revision in the `fix/ra4m1-usb-out-zlp` working tree, with
`n > 0 &&` removed from the `usbReceive()` callback condition in
`src/machine/machine_ra4m1_usb.go`. Both builds targeted
`arduino-uno-r4-wifi` with `-serial=usb -scheduler=tasks`. Both runs used
the same host binary, transfer patterns, and verdict criteria.

| Case | Bulk OUT (B) | Before: callbacks and receive lengths (B) | After: callbacks and receive lengths (B) | PASS (before → after) |
| --- | --- | --- | --- | ---: |
| 1 | `[1]` | 1 `[1]` | 1 `[1]` | 100 → 100 |
| 2 | `[63]` | 1 `[63]` | 1 `[63]` | 100 → 100 |
| 3 | `[64]` | 1 `[64]` | 1 `[64]` | 100 → 100 |
| 4 | `[0]` | 0 `[]` | 1 `[0]` | 0 → 100 |
| 5 | `[64, 0]` | 1 `[64]` | 2 `[64, 0]` | 0 → 100 |
| 6 | `[0, 0]` | 0 `[]` | 2 `[0, 0]` | 0 → 100 |
| 7 | `[0, 1]` | 1 `[1]` | 2 `[0, 1]` | 0 → 100 |

Both RA4M1 CSVs matched the originals on the Pi by SHA-256.

```text
6d8d19638e4bdbb28ddbf9e0a8dc4fa26d974bb265ff037f2b08c704893bee0e  t13-ra4m1-before-fix-100-sweeps-20261216.csv
2dde78318787237d6f43ae5c6db2aabd5ada84526c967a52e68529922731cdb5  t13-ra4m1-after-fix-100-sweeps-20261216.csv
```

## Shared USB protocol

The RP2040 and RA4M1 firmware share the USB interface and EP0 responses
below. RP2350 and ESP32-S3 ports could use the same host binary and
verdict criteria by implementing this interface and its responses. These
ports are future work. The ESP32-S3 port would use the device side of the
programmable USB OTG peripheral. For a different USB ID, pass the actual
values with `-vid 0xVVVV -pid 0xPPPP`.

- In the active Full-Speed USB configuration, interface 0, alternate
  setting 0 is Vendor Specific. The Bulk OUT endpoint is `0x01` with
  a 64 B maximum packet size.
- Interface-recipient Vendor IN requests (`bmRequestType=0xC1`,
  `wIndex=0`) access the log. `bRequest=0x51` clears the log and sets
  the trial ID to `wValue`. `0x52` returns the log for that same ID.
- The 24 B response starts with the 4 B magic `T13A`, followed by a
  2 B trial ID and 2 B callback count, both little endian. The remaining
  16 B contain the first 16 receive lengths in order. The count check
  also detects more than 16 callbacks.
- When SETUP and Bulk OUT completion are both pending, the Pico USB IRQ
  handles SETUP first. After the last Bulk OUT completes, the host issues
  two EP0 read requests and uses the second response for the verdict.
  Firmware logging continues between requests.

The test compares libusb transfer completions with TinyGo's callback log.
Checking waveforms or packets on the bus requires a separate USB analyzer.
