//go:build (rp2040 || rp2350 || arduino_uno_r4_wifi || arduino_uno_r4_minima) && serial.usb

package main

import (
	"cdctest/internal/testboard"
	"cdctest/t14/internal/protocol"
	"machine"
	"machine/usb"
	"machine/usb/descriptor"
	"time"
)

var descriptors = descriptor.Descriptor{
	Device: []byte{
		18, descriptor.TypeDevice, 0, 2, 0, 0, 0, protocol.PacketSize,
		byte(protocol.VendorID & 0xff), protocol.VendorID >> 8,
		byte(protocol.ProductID & 0xff), protocol.ProductID >> 8,
		byte(protocol.Revision & 0xff), protocol.Revision >> 8, 0, usb.IPRODUCT, 0, 1,
	},
	Configuration: []byte{
		9, descriptor.TypeConfiguration, 32, 0, 1, 1, 0, 0x80, 50,
		9, descriptor.TypeInterface, protocol.Interface, 0, 2, 0xff, 0, 0, 0,
		7, descriptor.TypeEndpoint, protocol.BulkOut, 2, protocol.PacketSize, 0, 0,
		7, descriptor.TypeEndpoint, protocol.InterruptIn, 3, protocol.PacketSize, 0, 1,
	},
}

func main() {
	testboard.InitHeartbeat()
	machine.USBDev.Detach()
	time.Sleep(250 * time.Millisecond)

	usb.VendorID = protocol.VendorID
	usb.ProductID = protocol.ProductID
	usb.Product = protocol.Product
	machine.ConfigureUSBEndpoint(descriptors, []usb.EndpointConfig{
		{Index: protocol.BulkOut, Type: usb.ENDPOINT_TYPE_BULK, RxHandler: echo},
		{Index: protocol.InterruptIn & 0x7f, Type: usb.ENDPOINT_TYPE_INTERRUPT, IsIn: true},
	}, nil)
	machine.USBDev.Attach()

	for on := true; ; on = !on {
		testboard.Set(testboard.Heartbeat, on)
		time.Sleep(500 * time.Millisecond)
	}
}

func echo(data []byte) {
	if len(data) == protocol.PayloadSize {
		machine.SendUSBInPacket(protocol.InterruptIn&0x7f, data)
	}
}
