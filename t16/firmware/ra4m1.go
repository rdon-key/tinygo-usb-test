//go:build ra4m1 && serial.usb

package main

import (
	"device/renesas"
	"encoding/binary"
	"machine"
)

//go:extern machine.usbPipeUsed
var pipeUsed [10]bool

func heartbeatPin() machine.Pin { return machine.LED }

func deviceState() byte { return byte(renesas.USBFS.INTSTS0.Get() >> 4 & 7) }
func controllerDefault() bool {
	const deviceStateChange = 1 << 12
	return renesas.USBFS.INTSTS0.Get()&(0x70|deviceStateChange) == 0x10
}

func hardwareSnapshot(s *[snapshotSize]byte) {
	u := renesas.USBFS
	s[16], s[17] = deviceState(), 2
	var used uint16
	for pipe := 1; pipe < len(pipeUsed); pipe++ {
		if pipeUsed[pipe] {
			used |= 1 << pipe
		}
	}
	binary.LittleEndian.PutUint16(s[24:], used)
	binary.LittleEndian.PutUint16(s[26:], u.BRDYENB.Get()|u.BEMPENB.Get()|u.NRDYENB.Get())
	binary.LittleEndian.PutUint16(s[28:], u.DCPCTR.Get())
}
