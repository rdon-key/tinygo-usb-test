//go:build arduino_uno_r4_wifi && serial.usb

package main

import (
	"machine"
	"machine/usb/cdc"
	"time"
)

// D2-D5 are external status LEDs; the onboard D13 LED is the heartbeat.
const activeHigh = true

var testUSB = cdc.USB

func led(pin machine.Pin, on bool) { pin.Set(on == activeHigh) }
func showTest(on bool)             { led(machine.D2, on) }
func showWaiting(on bool)          { led(machine.D3, on) }
func showReading(on bool)          { led(machine.D4, on) }
func showError()                   { led(machine.D5, true) }

func boardInit() {
	for _, pin := range [...]machine.Pin{machine.D2, machine.D3, machine.D4, machine.D5, machine.LED} {
		pin.Configure(machine.PinConfig{Mode: machine.PinOutput})
		led(pin, false)
	}
	go func() {
		for {
			led(machine.LED, true)
			time.Sleep(500 * time.Millisecond)
			led(machine.LED, false)
			time.Sleep(500 * time.Millisecond)
		}
	}()
}
