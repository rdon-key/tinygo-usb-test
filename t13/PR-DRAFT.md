# machine: Report zero-length USB OUT packets on RA4M1

On the Arduino UNO R4 WiFi, a zero-length bulk OUT transfer completes on the host, but the registered RA4M1 receive callback is skipped. `usbReceive()` reads the FIFO length and clears the FIFO for a zero-length packet, then the `n > 0` guard prevents the receive handler from seeing it.

Remove the `n > 0` guard in `src/machine/machine_ra4m1_usb.go` so a registered receive handler is called with a zero-length slice for a zero-length packet. The handler's return value still controls whether the OUT pipe is set to NAK until `AckUsbOutTransfer`.

## Hardware validation

Ran T13 from a Raspberry Pi 3 using libusb. Each run repeated seven bulk OUT patterns 100 times. The host checks the completed transfer lengths and reads the callback count and ordered receive lengths over EP0. Each `0` in a pattern is a separate zero-length bulk transfer.

The UNO R4 WiFi firmware was built from TinyGo `9065448c` before the change and from the same revision with the guard removed after the change, using `-target=arduino-uno-r4-wifi -serial=usb -scheduler=tasks`. Both RA4M1 runs used the same host binary and pass criteria. A Raspberry Pi Pico provides an RP2040 reference run.

| Hardware | PASS / trials | FAIL | TIMEOUT | ERROR | ABORTED |
| --- | ---: | ---: | ---: | ---: | ---: |
| Raspberry Pi Pico (RP2040 reference) | 700/700 | 0 | 0 | 0 | 0 |
| Arduino UNO R4 WiFi (before) | 300/700 | 400 | 0 | 0 | 0 |
| Arduino UNO R4 WiFi (after) | 700/700 | 0 | 0 | 0 | 0 |

Before the change, each pattern containing a zero-length transfer failed all 100 times. The recorded receive lengths for `[0]`, `[64, 0]`, `[0, 0]`, and `[0, 1]` were `[]`, `[64]`, `[]`, and `[1]`, respectively. After the change, all seven patterns produced the expected callback counts and receive lengths in order.

CSV attachments for the three hardware runs

- `t13-rp2040-100-sweeps-20261215.csv`
- `t13-ra4m1-before-fix-100-sweeps-20261216.csv`
- `t13-ra4m1-after-fix-100-sweeps-20261216.csv`
