# T21 MIDI IN pending transfer across Bus Reset

## Static finding and proposed fix

At the prepared TinyGo HEAD `4c8d4d4ee7821f2b26c597b23e04250f55778ed0`,
`src/machine/usb/adc/midi/midi.go` registers EP3 IN/OUT but passes an empty
`SetupConfig` list in `newMidi()` (line 41, 60). `Write()` splits a message
into four-byte packets (line 80). `tx()` marks `waitTxc` before sending the
first packet and queues later packets (line 111). `TxHandler()` is the only
path that clears `waitTxc` and advances the queue (line 99). The ring buffer
has a `Clear()` operation, but the MIDI class never calls it on configuration
stop (`buffer.go`, line 49). The `SendUSBInPacket` result and `RingBuffer.Put`
result are ignored; `Write` can report accepted bytes without a guaranteed
USB transfer. Those return-value issues are distinct from this reset test.

`usbStopConfiguration()` sets `InitEndpointComplete=false` and invokes class
stop handlers (`src/machine/usb.go`, line 385). Bus Reset calls it before
disabling endpoints (`machine_rp2040_usb.go`, line 139). Both
`SET_CONFIGURATION(0)` and nonzero reconfiguration call it in
`usbSetConfiguration()` (line 334). Because MIDI has no handler, its queue and
`waitTxc` survive. Reconfiguration enables a fresh endpoint but does not
resume the old software queue. A later `Write` only appends to that queue if
`waitTxc` is still true. This is a confirmed code path; its occurrence on the
Pico remains unmeasured until the human-run test.

HID now registers `ResetHandler` and `StopHandler` in `usb/hid/hid.go`
(lines 66-67), and its stop path resets the shared transmit queue. MIDI can
use the existing `StopHandler` on interface **2**, the Audio Control interface.
The descriptor also has MIDI Streaming interface 3, but the current
`usb.NumberOfInterfaces` handler array only has indices 0-2. The minimal
logical fix is to invalidate the pending MIDI transfer and clear the MIDI
ring in that stop callback. A production fix must synchronize this operation
with `Write` and `TxHandler` when another core can call `Write`; the current
ring buffer publishes its head before copying data and has no such lock.
This test deliberately does not add the fix or change TinyGo.

## Purpose and evidence

This is an RP2040 `pico`, `tasks`, `-opt=z` reproducer for MIDI transmit state
remaining set after the USB controller abandons an IN transfer. The firmware
uses the current `machine/usb/adc/midi` implementation without changing TinyGo.
It registers diagnostic lifecycle callbacks on the unused interface 1 handler
slot, and vendor requests on interface 2. The diagnostic callback records
state; it does not clear the MIDI queue or `waitTxc` or occupy the MIDI stop
handler slot needed by a future fix.

The host claims the MIDI interfaces without submitting an IN request. It asks
the firmware to write two distinct four-byte USB-MIDI packets. Before reset,
the first packet must be owned by EP3 IN (`FULL | AVAILABLE`), the second is
queued, and the completion count must be zero. The host then calls
`libusb_reset_device`. The first class stop callback must still see the pending
EP3 IN buffer and zero completions. After re-enumeration, EP3 IN must be empty
and the completion count unchanged. These observations distinguish an
abandoned transfer from a transfer that completed before reset.

The host then asks for one new packet and reads EP3 IN. `REPRODUCED` requires
the proven preconditions above, a successful post-reset `Write` of four bytes,
an empty EP3 IN buffer, and a bounded IN timeout. `NOT_REPRODUCED` means the
new packet arrived intact. An old or malformed packet is `FAIL`.
`NOT_TESTED` means the pending-transfer/reset preconditions could not be
proved. USB, host, BuildID, or diagnostic errors are `ERROR`. A firmware build
or flash is not a test result.

The run script stops on `NOT_TESTED`, `FAIL`, and `ERROR`. A requested run count
flashes fresh firmware before each trial. CSV and individual logs are saved in
a new `results/<timestamp>/` directory. No trial is retried automatically.

The test also records how many times `usbStopConfiguration` and
`usbStartConfiguration` invoked the diagnostic callbacks. It tests Bus Reset
followed by reconfiguration. `SET_CONFIGURATION(0)` follows the same stop path
in TinyGo but is not a separate stimulus in this reproducer.

GP28 is a heartbeat only. Its polarity is not used for a verdict.

## Build on Windows

From `C:\Users\user\work\tinygo-usb-test` in PowerShell:

```powershell
./t21/build.ps1
```

The script uses `C:\Users\user\work\tinygo` as `TINYGOROOT` and the existing
`tinygo-TG-20261229-006.exe` compiler. It creates
`build/t21-midi-prep-20261229-v2/` with the UF2, source, manifest, log, host
source, and run script. The manifest records the current TinyGo HEAD,
compiler hash, source hash, BuildID, and UF2 hash. The script refuses to
overwrite that output directory.

## Prepare the Raspberry Pi

Transfer the whole build directory to the Pi, retaining its name, then build
the host program. These preparation commands do not touch the Pico:

```powershell
scp -r .\build\t21-midi-prep-20261229-v2 user@192.168.0.52:/home/user/cdctest/build/
scp .\run-mcu-common.sh user@192.168.0.52:/home/user/cdctest/
```

```sh
ssh user@192.168.0.52
cd /home/user/cdctest/build/t21-midi-prep-20261229-v2
bash -n run.sh
bash -n /home/user/cdctest/run-mcu-common.sh
/usr/local/go/bin/go build -o t21-pc ./pc
sha256sum t21-pico-tasks.uf2
```

The host requires Go, `pkg-config`, and libusb 1.0 development files. Before
running, identify the target Pico on the physical USB port and verify the
BOOTSEL mountpoint. The runner calls `batch_flash()` from the repository's
existing `run-mcu-common.sh`. It asks the operator to put the Pico into
BOOTSEL and type `READY`, then checks the selected physical port, USB ID,
mount source, and Board-ID before copying the UF2. It waits for the runtime
USB ID after the copy. No automatic 1200-baud BOOTSEL entry is used.

## Human-run test

On the Pi, after checking the target Pico and port:

```sh
cd /home/user/cdctest/build/t21-midi-prep-20261229-v2
bash run.sh 1 1-1.2 /media/user/RPI-RP2
```

For a planned finite repetition, replace `1` with the requested count.
The script builds its own host binary in a new result directory and calls the
shared flash function before each trial. Each trial requires an operator
`READY` response after BOOTSEL and mount verification. It stops on an invalid
result. The new result directory preserves `console.log`, per-trial flash and
enumeration logs, trial CSV/logs, and the aggregate CSV. Do not repeat an
abnormal trial without reviewing these files.

The host confirms the runtime BuildID through a vendor control request. It
uses interface 2 for diagnostics and claims interfaces 2 and 3 so the Linux
MIDI driver cannot consume the pending IN packet. The MIDI endpoints are EP3
OUT and EP3 IN. No MIDI note sequence or audible output is needed.
