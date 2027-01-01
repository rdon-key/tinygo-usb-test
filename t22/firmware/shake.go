//go:build shake

package main

import (
	"machine/usb/hid"
	_ "machine/usb/hid/mouse" // adds the HID interface
	"runtime"
)

var random uint32 = 1

// jitter returns a random value from 0 to 2n, so the delay has no fixed rhythm.
func jitter(n uint32) uint32 {
	random ^= random << 13
	random ^= random >> 17
	random ^= random << 5
	return random % (2*n + 1)
}

// startLoad keeps a second IN endpoint busy. The reports do not move the mouse.
func startLoad() {
	go func() {
		report := []byte{1, 0, 0, 0, 0}
		for {
			hid.SendReport(report)
			runtime.Gosched()
		}
	}()
}
