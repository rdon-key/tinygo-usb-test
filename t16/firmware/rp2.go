//go:build (rp2040 || rp2350) && serial.usb

package main

import (
	"encoding/binary"
	"machine"
	"runtime/volatile"
	"unsafe"
)

//go:extern machine.epXPIDResetIn
var resetIn [16]bool

//go:extern machine.epXPIDResetOut
var resetOut [16]bool

//go:extern machine.epXdata0In
var nextIn [16]bool

//go:extern machine.epXdata0Out
var nextOut [16]bool

func heartbeatPin() machine.Pin { return machine.GP28 }

func dpram(offset uintptr) uint32 {
	return (*volatile.Register32)(unsafe.Pointer(uintptr(0x50100000) + offset)).Get()
}

func hardwareSnapshot(s *[snapshotSize]byte) {
	s[16] = address()
	s[17] = 1 // RP2 register layout.
	if stressTrial {
		// The CDC writer is on core 1. Avoid reading its PID and DPRAM state.
		return
	}
	for i, offset := range [...]uintptr{0x08, 0x10, 0x14} {
		if dpram(offset)>>31 != 0 {
			s[18] |= 1 << i
		}
	}
	for i, offset := range [...]uintptr{0x88, 0x90, 0x94, 0x80, 0x84} {
		binary.LittleEndian.PutUint32(s[24+4*i:], dpram(offset))
	}
	if resetIn[1] {
		s[19] |= 1
	}
	if resetIn[2] {
		s[19] |= 2
	}
	if resetOut[2] {
		s[19] |= 4
	}
	if nextIn[1] {
		s[19] |= 8
	}
	if nextIn[2] {
		s[19] |= 16
	}
	if nextOut[2] {
		s[19] |= 32
	}
}
