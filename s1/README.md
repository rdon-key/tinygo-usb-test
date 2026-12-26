# S1: USB CDC RX data loss

Reproduce a short CDC receive result on the Raspberry Pi Pico (RP2040).
The host writes a deterministic byte sequence (0-255 repeated). After
reading the first byte, the Pico pauses for five seconds, then reads for
three seconds and reports the received length and SHA-256.

## Build, flash, and run

Use TinyGo 0.43.0 for the original reproduction and Go 1.20 or newer on
Windows or Linux. Run from the repository root in Bash (Git Bash on
Windows). Enter BOOTSEL on the verified Pico and copy `build/s1-pico.uf2`
to its `RPI-RP2` volume. After reboot, set `PORT` to the verified CDC port.

```sh
mkdir -p build
(cd s1/firmware && tinygo build -target=pico -scheduler=tasks -o ../../build/s1-pico.uf2 .)
go -C s1/host build -o ../../build/s1-host .
./build/s1-host -port "$PORT" -size 1024
```

On Windows, append `.exe` to the host build output and invocation.
Each execution runs one trial. Reset the board between runs. The default
size is 1024 B. Sizes 512, 513, 1024, and 2048 B are useful comparison points.

## Verdict

A trial passes when both the received length and SHA-256 match. A mismatch
is `FAIL`. An expired host send or result deadline is `TIMEOUT`; a
communication error or invalid result is `ERROR`. The host prints the result
to the console.

The original 1024 B trial on Pico with TinyGo 0.43.0 reported 513 B and a
SHA-256 mismatch. See the
[historical S1 README](https://github.com/rdon-key/tinygo-usb-test/blob/fbd5ebe9c58a279a851429b01d305566a36e81f7/s1/README.md)
and [T12](../t12/README.md) for the configurable observation-window test.
