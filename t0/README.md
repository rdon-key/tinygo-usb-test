# T0: USB CDC and LED operation

Use a Raspberry Pi Pico (RP2040), TinyGo 0.44.0, a Linux host with Go,
and four external status LEDs. Verify polarity and current-limiting
resistors. The firmware's `activeHigh` constant defaults to HIGH-on.

| GPIO | Function |
| --- | --- |
| GP14, GP15, GP26, GP27 | LEDs 1-4, controlled by the host in that order |
| GP28 | Independent heartbeat, 500 ms on and 500 ms off |

## Build, flash, and run

Run from the repository root. Enter BOOTSEL on the verified Pico and copy
`build/t0-pico.uf2` to its `RPI-RP2` volume. After re-enumeration set `PORT`
to its CDC port, or omit `-port` to auto-select a sole matching Pico.

```sh
mkdir -p build
tinygo build -target=pico -scheduler=tasks -o build/t0-pico.uf2 ./t0/firmware/main.go
go build -o build/t0-pc ./t0/pc/main.go
./build/t0-pc -port "$PORT" -count 1 -hold 1s
```

The host sends LF-terminated ASCII commands. It begins with `ALL OFF`,
then sends `ON` and `OFF` commands for each GPIO with the specified hold
time between them. On exit it attempts another `ALL OFF`. Use `-count 0`
to repeat until interrupted. See the [Linux launcher](../README.md#optional-linux-launcher-for-t0t11)
for a Make-based workflow.

## Verdict

Visually confirm that GP14, GP15, GP26, and GP27 light one at a time in
order and finish off, while GP28 continues blinking. Ctrl+C during a hold
also triggers the final all-off attempt. The host reports `SENT` when
all commands for the iteration were written. The firmware sends no reply,
so the LED verdict requires visual observation. A write error is `FAIL`,
a two-second command deadline is `TIMEOUT`, and a signal during a cycle
is `ABORTED`. CSV files are written under `t0/results/`.
