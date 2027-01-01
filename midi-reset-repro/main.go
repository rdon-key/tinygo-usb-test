//go:build rp2040 && serial.usb

package main

import (
	"machine"
	"machine/usb/adc/midi"
	"time"
)

// Repeated writes keep MIDI IN busy while the host issues a USB Bus Reset.
func main() {
	port := midi.Port()
	heartbeat := machine.Pin(28)
	heartbeat.Configure(machine.PinConfig{Mode: machine.PinOutput})
	lastBlink := time.Now()

	for {
		for i := 0; i < 32; i++ {
			port.NoteOn(0, 1, midi.C4, 64)
			port.NoteOff(0, 1, midi.C4, 0)
		}
		if time.Since(lastBlink) >= 250*time.Millisecond {
			heartbeat.Set(!heartbeat.Get())
			lastBlink = time.Now()
		}
		time.Sleep(time.Millisecond)
	}
}
