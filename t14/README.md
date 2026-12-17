# T14 — USB configuration and endpoint transfers

T14 checks whether TinyGo firmware can still exchange data over USB after
Linux reapplies a configuration, unconfigures and reconfigures the device,
or resets it. The firmware exposes a full-speed, vendor-specific interface
with configuration 1 and interface 0, alternate setting 0. It echoes 16-byte
messages from Bulk OUT (`0x04`) to Interrupt IN (`0x85`). Both endpoints use
64-byte maximum packets, and the Interrupt IN interval is 1 ms.

| Mode | Operation before checking the echo |
| --- | --- |
| `baseline` | Use configuration 1 already selected by Linux. |
| `same` | Set configuration 1 again. |
| `cycle` | Set configuration 0, verify it through EP0, then set configuration 1. |
| `reset` | Issue a libusb device reset and check the configuration restored by Linux. |

Each iteration passes when the requested operations succeed, the device
reports configuration 1, and two distinct 16-byte payloads return with exact
length and content. The transition modes first check the same echo on the
initial configuration. This preliminary check is outside the iteration count.

An operation error or mismatch is `FAIL`, a deadline expiry is `TIMEOUT`,
and an observed interruption is `ABORTED`. The run stops on the first
nonpassing operation. Each run writes a separate CSV to `results/` by
default. Use `-out` to choose another directory.

Use a Raspberry Pi Pico, Pico 2, or Arduino UNO R4 WiFi and a Linux host
with libusb. The heartbeat toggles every 500 ms on GP28 for Pico and Pico 2
or the built-in LED for UNO R4 WiFi. For an external LED, verify polarity
and the current-limiting resistor. The echo check determines USB health.

See [Build, flash, and run T14](REPRODUCE.md).

## Reproduce the RA4M1 failure

On an Arduino UNO R4 WiFi with firmware built before the RA4M1 USB pipe
management fix, start from fresh USB enumeration and run
`./t14-pc -mode same -count 1` on Linux. Reboot the board, then run
`./t14-pc -mode cycle -count 1`.

In the reproduced failure, both modes completed the initial echoes, the
configuration change, and the first post-change Bulk OUT transfer. The
first post-change Interrupt IN transfer on `0x85` returned
`LIBUSB_ERROR_PIPE (-9)` with 0 of the expected 16 bytes.

With firmware built after the fix, both modes should report configuration 1,
return both 16-byte echoes with exact content, and report `PASS`.
