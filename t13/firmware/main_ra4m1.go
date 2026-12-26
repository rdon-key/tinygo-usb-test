//go:build arduino_uno_r4_wifi && serial.usb

package main

import (
	"machine"
	"time"

	"cdctest/t13/internal/firmware"
)

func main() {
	// -serial=usb enables the RA4M1 driver, selects native USB on P4_08,
	// and starts USB at boot. Disconnect long enough for the host to
	// discard the startup descriptors before switching to T13.
	machine.USBDev.Detach()
	time.Sleep(250 * time.Millisecond)
	firmware.Run(machine.LED, machine.USBDev.Attach)
}
