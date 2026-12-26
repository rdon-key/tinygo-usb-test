# T12: USB CDC RX data integrity

Compare the length and SHA-256 of bytes received during a fixed observation
window after the device pauses its CDC reads. Use a Raspberry Pi Pico (RP2040),
TinyGo (original v2 build with 0.43.0), and Go 1.20 or newer on Windows or
Linux. Use the v2 firmware and host together.

## Build, flash, and run

Run from the repository root in Bash (Git Bash on Windows). Enter BOOTSEL
on the verified Pico and copy `build/t12-pico.uf2` to its `RPI-RP2` volume.
After reboot, discover the port with `tinygo ports`, set `PORT` to its
actual name, and close other serial monitors.

```sh
mkdir -p build
(cd t12/firmware && tinygo build -target=pico -scheduler=tasks -o ../../build/t12-pico.uf2 .)
go -C t12/pc build -o ../../build/t12-pc .
./build/t12-pc -port "$PORT" -size 64 -pause 0ms
./build/t12-pc -port "$PORT" -size 4096 -pause 1s
```

On Windows, append `.exe` to the host build output and invocation.
Build without `-trimpath` to use the default output directory, or use an
absolute `-out` path.

| Option | Default and range |
| --- | --- |
| `-size` | 4096 B, from 1 B to 16 MiB |
| `-pause` | 1 s, from 0 to 60 s in whole milliseconds |
| `-observe` | 3 s, from 1 ms to 60 s in whole milliseconds |
| `-count` | 1, or 0 to continue until interrupted |
| `-timeout` | 5 s, from 100 ms to 60 s for READY and result grace |
| `-out` | `t12/results`, relative to the repository root |

The firmware starts the pause just before sending READY. It starts observing
when reads resume. The host's send deadline is the pause plus observation
duration from READY. It allows an additional `-timeout` for the result.

| GPIO | Function |
| --- | --- |
| GP14 | Trial active |
| GP15 | Read pause |
| GP26 | Reading |
| GP27 | Latched receive-count mismatch or firmware error |
| GP28 | Heartbeat, toggles every 500 ms |

Verify external LED polarity and current-limiting resistors. The firmware
uses active-high LEDs.

## Verdict

A trial passes when the host writes the entire payload, the reported
length and SHA-256 match, and the host sends the completion acknowledgment.
A valid result with a length or hash mismatch is `FAIL`. An expired
deadline is `TIMEOUT`, an interrupted trial is `ABORTED`, and other
incomplete or invalid exchanges are `ERROR`. The host stops at the
first nonpassing trial.

The v2 CSV records both the verdict and data comparison, including
`UNKNOWN` when the host could not compare a valid result with a complete
send. A short result measures the bytes missing from the observation
window. A delayed arrival can also cause a short result.
