//go:build arduino_uno_r4_wifi

package testboard

import "machine"

// The four status LEDs are external. D13 is the onboard heartbeat LED.
const (
	LED14     = machine.D2
	LED15     = machine.D3
	LED26     = machine.D4
	LED27     = machine.D5
	Heartbeat = machine.LED
)

// The RA4M1 runs the tasks scheduler on one core.
func Core() uint32 { return 0 }
