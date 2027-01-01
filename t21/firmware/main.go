//go:build rp2040 && serial.usb

package main

import (
	"encoding/binary"
	"machine"
	"machine/usb"
	"machine/usb/adc/midi"
	"machine/usb/descriptor"
	"runtime/volatile"
	"time"
	"unsafe"
)

const (
	requestArm    = 0x60
	requestStatus = 0x61
	requestPost   = 0x62
	requestID     = 0x63
	statusSize    = 32
)

var buildID = "unidentified"

var (
	armed           bool
	token           uint16
	writeBytes      byte
	completions     uint16
	stops           uint16
	starts          uint16
	stopBuffer      uint32
	stopCompletions uint16
	stopRecorded    bool
)

func ep3Buffer() uint32 {
	return (*volatile.Register32)(unsafe.Pointer(uintptr(0x50100000 + 0x98))).Get()
}

func ep3Control() uint32 {
	return (*volatile.Register32)(unsafe.Pointer(uintptr(0x50100000 + 0x18))).Get()
}

func stopped() {
	stops++
	if armed && !stopRecorded {
		stopBuffer = ep3Buffer()
		stopCompletions = completions
		stopRecorded = true
	}
}

func started() { starts++ }

func completed() { completions++ }

func setup(s usb.Setup) bool {
	if s.WIndex != 2 || s.WLength > 64 {
		return false
	}
	switch {
	case s.BmRequestType == 0x41 && s.BRequest == requestArm && s.WLength == 0:
		if armed || !machine.USBDev.InitEndpointComplete {
			return false
		}
		token = uint16(s.WValueL) | uint16(s.WValueH)<<8
		armed = true
		data := [8]byte{0x09, 0x90, 0x3c, 0x40, 0x08, 0x80, 0x3c, 0x00}
		n, _ := midi.Port().Write(data[:])
		writeBytes = byte(n)
		machine.SendZlp()
		return true
	case s.BmRequestType == 0x41 && s.BRequest == requestPost && s.WLength == 0:
		if !armed || !machine.USBDev.InitEndpointComplete ||
			token != uint16(s.WValueL)|uint16(s.WValueH)<<8 {
			return false
		}
		data := [4]byte{0x09, 0x90, 0x3d, 0x40}
		n, _ := midi.Port().Write(data[:])
		writeBytes = byte(n)
		machine.SendZlp()
		return true
	case s.BmRequestType == 0xc1 && s.BRequest == requestStatus && s.WLength == statusSize:
		var out [statusSize]byte
		copy(out[:4], "T21\x01")
		binary.LittleEndian.PutUint16(out[4:], token)
		if armed {
			out[6] = 1
		}
		out[7] = writeBytes
		binary.LittleEndian.PutUint16(out[8:], completions)
		binary.LittleEndian.PutUint16(out[10:], stops)
		binary.LittleEndian.PutUint16(out[12:], starts)
		binary.LittleEndian.PutUint32(out[14:], ep3Buffer())
		binary.LittleEndian.PutUint32(out[18:], stopBuffer)
		binary.LittleEndian.PutUint16(out[22:], stopCompletions)
		if ep3Control()&0x80000000 != 0 {
			out[24] = 1
		}
		machine.SendUSBInPacket(0, out[:])
		return true
	case s.BmRequestType == 0xc1 && s.BRequest == requestID && s.WLength == 64:
		var out [64]byte
		copy(out[:], buildID)
		machine.SendUSBInPacket(0, out[:])
		return true
	}
	return false
}

func init() {
	m := midi.Port()
	m.SetTxHandler(completed)
	machine.ConfigureUSBEndpoint(descriptor.CDCMIDI, nil, []usb.SetupConfig{
		{Index: 1, ResetHandler: started, StopHandler: stopped},
		{Index: 2, Handler: setup},
	})
}

func main() {
	led := machine.Pin(28)
	led.Configure(machine.PinConfig{Mode: machine.PinOutput})
	for {
		led.Set(!led.Get())
		time.Sleep(250 * time.Millisecond)
	}
}
