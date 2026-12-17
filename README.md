# TinyGo USB Reproducers

Independent USB tests for TinyGo boards. Each case describes its firmware, host
program, stimulus, and pass criteria. Use the firmware and host from the same case.

| Case | What it checks | Boards |
| --- | --- | --- |
| [T0](t0/README.md) | Visually verify CDC-controlled LED sequencing | Pico |
| [T1](t1/README.md) | Baseline ASCII PING/PONG exchange | Pico |
| [T2](t2/README.md) | Payload and frame boundaries, including zero-length payloads | Pico |
| [T3](t3/README.md) | Ordering and integrity during burst transfers | Pico |
| [T4](t4/README.md) | Integrity and counts during full-duplex transfers | Pico |
| [T5](t5/README.md) | Frame integrity with concurrent or serialized CDC writers | Pico |
| [T6](t6/README.md) | Closing and reopening a CDC port without re-enumeration | Pico |
| [T7](t7/README.md) | Recovery after software Detach/Attach while idle | Pico |
| [T8](t8/README.md) | Recovery after software Detach/Attach during RX | Pico |
| [T9](t9/README.md) | Recovery after software Detach/Attach during TX | Pico |
| [T10](t10/README.md) | Detach/Attach during bidirectional traffic and a scheduler workload | Pico |
| [T11](t11/README.md) | Re-enumeration and communication after verified port power cycling | Pico |
| [T12](t12/README.md) | CDC receive length and SHA-256 after a configurable read pause | Pico |
| [T13](t13/README.md) | Bulk OUT receive callbacks for zero-length packets | Pico, UNO R4 WiFi |
| [T14](t14/README.md) | Endpoint transfers after reconfiguration or USB reset | Pico, Pico 2, UNO R4 WiFi |
| [S1](s1/README.md) | CDC receive loss after a fixed five-second read pause | Pico |
| [S2](s2/README.md) | Receive data corruption under RingBuffer contention | Pico, Pico 2, M5Stamp S3A |

## Host requirements

- **T0-T11** use Go on Linux with access to the CDC device and sysfs. Build Pico
  firmware with TinyGo 0.44.0. T11 additionally needs `uhubctl` and a verified
  external hub with dedicated per-port power switching.
- **T12, S1, S2** use Go on Windows or Linux with access to the selected serial
  port. Their Go host programs use the standard library. See their READMEs for
  TinyGo versions and board targets.
- **T13, T14** use native Linux Go with cgo, a C compiler, `pkg-config`, and
  libusb development headers. See each case for the TinyGo build and flash
  instructions. UNO R4 WiFi requires a TinyGo revision with RA4M1 USB support.

## Flashing and selecting a CDC port

For a Pico UF2, enter BOOTSEL on the verified target and copy the UF2 to the
actual `RPI-RP2` volume. After it reboots, use `tinygo ports` or inspect
`/dev/serial/by-id/` on Linux, or check Device Manager on Windows. Close other
serial monitors and use the board's current port. In the examples,
`PORT` is a shell variable that you set to the verified port name.

Set one of these in Bash, replacing the example with your board's port.

```sh
PORT=/dev/ttyACM0  # Example for Linux
# PORT=COM3       # Example for Windows Git Bash
```

T0-T11 can auto-select a sole CDC device with VID:PID `2e8a:000a`. This ID
is shared by firmware builds, so match the physical board and flash the
correct test. Verify external LED polarity and current-limiting resistors.
A blinking heartbeat confirms only that the heartbeat is running.

<a name="optional-linux-launcher-for-t0t11"></a>

## Optional Linux launcher for T0-T11

Run from the repository root with GNU Make, Python 3, Go, and TinyGo on
`PATH`. Each case also has direct commands.

```sh
make help
make check
make build TEST=t1 SCHED=tasks
make run TEST=t1 COUNT=2
make test TEST=t1 SCHED=cores COUNT=2
```

`make check` builds, vets, and unit-tests the Linux hosts for T0-T11 and tests
the launcher. `make build` also builds the selected firmware under `build/`.
`make run` uses the installed firmware. `make flash` and `make test` require
exactly one verified Pico with an existing CDC port. Use manual BOOTSEL for
the first flash. After flashing, `make test` waits for the same USB location
and a new address before starting the host.

Set `SCHED=tasks` or `SCHED=cores`, `COUNT=0` for an unlimited run, and
`PORT="$PORT"` to select the port explicitly. Use `HOLD` for T0, `TIMEOUT`
and `INTERVAL` for T1-T11, and `ARGS` for the case-specific flags listed in
each README. `ENUM_TIMEOUT` controls the re-enumeration deadline in seconds.

The launcher saves each invocation under `<case>/results/<run-id>/`.
The host writes the trial CSV when a test runs. The metadata records the
firmware settings used by a successful launcher flash in the same invocation.
A standalone run records the installed firmware settings as unknown. When
reading CSVs with metadata headers, skip lines beginning with `#`.
