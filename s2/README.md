# S2: USB RX RingBuffer race

Compare received bytes under interrupt/reader contention on Raspberry Pi Pico
(RP2040), Pico 2 (RP2350), or M5Stamp S3A (ESP32-S3). This test exercises the
RingBuffer update-order issue discussed in
[TinyGo PR #6583](https://github.com/tinygo-org/tinygo/pull/6583).

## Build and flash

Use Go 1.20 or newer on Windows or Linux, and select the TinyGo revision
under test. Record the revision and receive path for each run. On the Pico
boards use USB CDC. On M5Stamp S3A use USB Serial/JTAG. Compare the
`Buffered()` FIFO-reading path with a revision using the PR's interrupt-driven
FIFO reads and the old RingBuffer. All builds use the tasks scheduler with a
single reader and no extra goroutines.

Run from the repository root in Bash (Git Bash on Windows). Build the
firmware for the board under test.

```sh
mkdir -p build
(cd s2/firmware && tinygo build -target=pico -scheduler=tasks -serial=usb -o ../../build/s2-pico.uf2 .)
(cd s2/firmware && tinygo build -target=pico2 -scheduler=tasks -serial=usb -o ../../build/s2-pico2.uf2 .)
(cd s2/firmware && tinygo build -target=m5stamp-s3a -scheduler=tasks -serial=usb -o ../../build/s2-s3.elf .)
go -C s2/host build -o ../../build/s2-host .
```

On Windows, append `.exe` to the host build output and invocation. For a
Pico board, copy its UF2 to the verified BOOTSEL volume (`RPI-RP2` or
`RP2350`). For M5Stamp S3A, verify the board and set `PORT` to its
programming port before using TinyGo's ESP32 flash helper.

```sh
(cd s2/firmware && tinygo flash -target=m5stamp-s3a -scheduler=tasks -serial=usb -port "$PORT" .)
```

## Run

Set `PORT` to the verified runtime serial port. Reset the board before each
trial. Start with 64 B and no pause, then compare 20,000 B trials with no
pause and a 20 ms pause. Run at least six trials per comparison condition.

```sh
./build/s2-host -port "$PORT" -size 64 -pause-ms 0
./build/s2-host -port "$PORT" -size 20000 -pause-ms 0
./build/s2-host -port "$PORT" -size 20000 -pause-ms 20
```

After the first byte, the firmware pauses reads, samples `Buffered()`,
then calls `ReadByte()` repeatedly until the buffer remains empty for 2 s
or 10 s have elapsed since reads resumed. A pause targets high buffer
occupancy. On the FIFO-reading ESP32-S3 path, the reported occupancy is
the software RingBuffer size after `Buffered()` drains the FIFO.

## Verdict

| Result | Meaning |
| --- | --- |
| PASS | Received count matches and all bytes match |
| DATA CORRUPTION | Count matches with one or more mismatched bytes |
| DATA LOSS | The host completed the write and the valid result reports fewer bytes within the observation window |
| COUNT MISMATCH | More bytes received than sent |
| TIMEOUT | Send or receive exceeded the deadline |
| ERROR | Communication or argument error, or invalid result |

An unequal count can shift byte positions. Treat the mismatch count as
positional differences and interpret it alongside the received length.
Corruption establishes the observed data mismatch. Identifying its cause
requires driver-level evidence.

Add `-detail` with payloads up to 65,536 B to capture the sent and received
bytes in `s2-sent.bin` and `s2-received.bin` in the working directory.
Save those files before another detailed run if you need both captures.
The reported insertions, omissions, and replacements are alignment
estimates.
