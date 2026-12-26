# T1: USB CDC baseline

Use a Raspberry Pi Pico (RP2040), TinyGo 0.44.0, and a Linux host with Go.
The host sends one ASCII `PING <sequence>\n` at a time and checks the
matching `PONG <sequence>\n`. The firmware accepts 1-20 decimal digits,
preserves leading zeros, and requires LF line endings.

| GPIO | Function |
| --- | --- |
| GP14 | Brief pulse for a valid request with DTR asserted |
| GP15 | Brief pulse when the reply is queued for the writer |
| GP26 | Unused |
| GP27 | Brief pulse for invalid input or absent DTR. Stays on after a send error or a one-second send stall. |
| GP28 | Independent heartbeat, 500 ms on and 500 ms off |

Verify external LED polarity and current-limiting resistors. The firmware's
`activeHigh` constant defaults to HIGH-on.

## Build, flash, and run

Run from the repository root. Enter BOOTSEL on the verified Pico and copy
`build/t1-pico.uf2` to its `RPI-RP2` volume. After re-enumeration set `PORT`
to its CDC port, or omit `-port` to auto-select a sole matching Pico.

```sh
mkdir -p build
tinygo build -target=pico -scheduler=tasks -o build/t1-pico.uf2 ./t1/firmware/main.go
go build -o build/t1-pc ./t1/pc/main.go
./build/t1-pc -port "$PORT" -count 100 -timeout 5s -interval 100ms
```

Use `-count 0` to repeat until interrupted. For a multicore comparison,
build and flash with `-scheduler=cores`. See the
[Linux launcher](../README.md#optional-linux-launcher-for-t0t11).

## Verdict

- **PASS** means the complete PONG matches the expected bytes within the deadline.
- **FAIL** means a mismatched response, a response over 64 bytes, or a device
  or transport error.
- **TIMEOUT** means the exchange deadline expired. Any partial response is recorded.
- **ABORTED** means SIGINT or SIGTERM interrupted an active exchange.

The host stops on the first nonpassing outcome and makes no retry. It writes
a new CSV under `t1/results/` by default. Set `-csv` to a new file in an
existing directory to select another path.
