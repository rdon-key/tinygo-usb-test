# T22: CDC echo under interrupt latency

Check a full-duplex CDC echo while the firmware disables interrupts for short
periods. The latency makes USB events pile up, so races in a USB driver are
more likely.

## Build and flash

Use Go 1.20 or newer on Windows or Linux, and select the TinyGo revision under
test. Run from the repository root in Bash (Git Bash on Windows). Build the
firmware for the board under test.

```sh
mkdir -p build
(cd t22/firmware && tinygo build -target=nicenano -scheduler=tasks -serial=usb -o ../../build/t22-nicenano.uf2 .)
(cd t22/firmware && tinygo build -target=pico -scheduler=tasks -serial=usb -o ../../build/t22-pico.uf2 .)
(cd t22/firmware && tinygo build -target=pico2 -scheduler=tasks -serial=usb -o ../../build/t22-pico2.uf2 .)
(cd t22/firmware && tinygo build -target=arduino-uno-r4-wifi -scheduler=tasks -serial=usb -o ../../build/t22-uno-r4.bin .)
go -C t22/pc build -o ../../build/t22-pc .
```

On Windows, append `.exe` to the host build output and invocation. Copy a UF2
to the verified bootloader volume. A nice!nano-compatible board without a reset
button enters the bootloader when RST touches GND twice within 0.5 s.

Add `-tags shake` for a stronger load. It varies each delay from zero to twice the
requested time, and sends empty mouse reports on a second IN endpoint.

## Run

The firmware enumerates as `cafe:5a22`, product `T22 CDC Interrupt Latency`. Set
`PORT` to its serial port. The LED must blink before a
trial. Run at least three trials per condition.

```sh
./build/t22-pc -port "$PORT" -delay-us 0 -duration 60s
./build/t22-pc -port "$PORT" -delay-us 100 -duration 60s
```

The host sends the delay to the firmware, so the same build runs both
conditions. The firmware needs no reset between trials unless it stalls. Only
compare boards that ran the same TinyGo revision.

## Verdict

| Result | Meaning |
| --- | --- |
| PASS | Every byte came back in order |
| DATA LOSS | The echo skipped part of the stream. The detail shows the size and offset |
| DATA CORRUPTION | The echo differs in another way |
| STALL | No echo for 5 s, and the board did not answer a new start request if the host could send one |
| TIMEOUT | The board did not start, or an OS call exceeded the deadline |
| ERROR | Communication or argument error, or invalid response |

Record whether the LED still blinks after a STALL. A stopped LED suggests that
an interrupt handler never returned. A blinking LED means that only the
transfer stopped. Neither result identifies the cause without driver-level
evidence.

A loss of 64 bytes is one full-speed bulk packet.
