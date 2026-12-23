//go:build arduino_uno_r4_wifi && serial.usb

package main

import (
	"encoding/binary"
	"machine"
	"machine/usb"
	"runtime/interrupt"
	"time"
	_ "unsafe"
)

//go:linkname deinitEndpoints machine.usbDeinitEndpoints
var deinitEndpoints func() bool

//go:linkname stopDataPipes machine.usbStopDataPipes
func stopDataPipes() bool

//go:linkname setupHandlers machine.usbSetupHandler
var setupHandlers [usb.NumberOfInterfaces]func(usb.Setup) bool

//go:linkname configuration machine.usbConfiguration
var configuration uint8

//go:linkname alternate machine.usbSetInterface
var alternate uint8

//go:linkname halted machine.isEndpointHalt
var halted bool

const (
	requestArm    = 0x51
	requestStatus = 0x52
	setupSlot     = 2
)

var (
	originalDeinit func() bool
	armed          bool
	injections     uint32
	stopResult     byte
	wasStopped     bool
	status         = [16]byte{'T', '1', '5', 1}
)

func failOnce() bool {
	deinitEndpoints = originalDeinit
	armed = false
	injections++
	wasStopped = !machine.USBDev.InitEndpointComplete
	stopResult = 2
	if stopDataPipes() {
		stopResult = 1
	}
	return false
}

func inspect(setup usb.Setup) bool {
	if setup.WValueL != 0 || setup.WValueH != 0 {
		return false
	}
	switch {
	case setup.BmRequestType == 0x40 && setup.BRequest == requestArm && setup.WLength == 0:
		if originalDeinit == nil || armed || configuration != 1 ||
			!machine.USBDev.InitEndpointComplete {
			return false
		}
		// Seed the shared bookkeeping without changing a hardware endpoint.
		alternate = 7
		halted = true
		armed = true
		deinitEndpoints = failOnce
		machine.SendZlp()
		return true
	case setup.BmRequestType == 0xc0 && setup.BRequest == requestStatus && setup.WLength == uint16(len(status)):
		binary.LittleEndian.PutUint32(status[4:8], injections)
		status[8] = configuration
		status[9] = alternate
		status[10] = boolByte(halted)
		status[11] = boolByte(machine.USBDev.InitEndpointComplete)
		status[12] = boolByte(armed)
		status[13] = stopResult
		status[14] = boolByte(wasStopped)
		machine.SendUSBInPacket(0, status[:])
		return true
	}
	return false
}

func boolByte(value bool) byte {
	if value {
		return 1
	}
	return 0
}

func main() {
	machine.USBDev.Detach()
	time.Sleep(250 * time.Millisecond)

	state := interrupt.Disable()
	usb.VendorID = 0xcafe
	usb.ProductID = 0x5a15
	usb.Product = "T15 CDC Recovery"
	originalDeinit = deinitEndpoints
	setupHandlers[setupSlot] = inspect
	machine.USBDev.Attach()
	interrupt.Restore(state)

	var packet [16]byte
	for offset := 0; ; {
		b, err := machine.Serial.ReadByte()
		if err != nil {
			time.Sleep(time.Millisecond)
			continue
		}
		packet[offset] = b
		offset++
		if offset == len(packet) {
			machine.Serial.Write(packet[:])
			offset = 0
		}
	}
}
