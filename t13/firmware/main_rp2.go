//go:build (pico || pico2) && serial.none

package main

import (
	"machine"

	"cdctest/t13/internal/firmware"
)

func main() {
	firmware.Run(machine.GP28, func() {
		// -serial=none leaves USB unconfigured until the T13 descriptors are ready.
		machine.USBDev.Configure(machine.UARTConfig{})
	})
}
