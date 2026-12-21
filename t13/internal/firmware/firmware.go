//go:build ((pico || pico2) && serial.none) || (arduino_uno_r4_wifi && serial.usb)

package firmware

import (
	"cdctest/t13/internal/protocol"
	"machine"
	"machine/usb"
	"machine/usb/descriptor"
	"time"
)

var descriptors = descriptor.Descriptor{
	Device: []byte{
		18, descriptor.TypeDevice, 0x00, 0x02, // USB 2.0
		0, 0, 0, 64, // Class at interface level, EP0 size
		0, 0, 0, 0, // VID/PID filled in by TinyGo
		0x00, 0x01, 0, usb.IPRODUCT, 0, 1, // bcdDevice, strings, one configuration
	},
	Configuration: []byte{
		9, descriptor.TypeConfiguration, 25, 0, 1, 1, 0, 0x80, 50, // Bus-powered, 100 mA
		9, descriptor.TypeInterface, 0, 0, 1, 0xff, 0, 0, 0, // Interface 0, vendor specific
		7, descriptor.TypeEndpoint, protocol.BulkOut, 0x02, protocol.PacketSize, 0, 0,
	},
}

// Both handlers run in the same USB IRQ. The main loop never accesses report.
var report = protocol.NewReport(0)

func receive(data []byte) {
	report.Record(len(data))
}

func setup(s usb.Setup) bool {
	if s.BmRequestType != protocol.RequestType || s.WIndex != 0 || s.WLength != protocol.ReportSize {
		return false
	}
	id := uint16(s.WValueL) | uint16(s.WValueH)<<8
	switch s.BRequest {
	case protocol.Arm:
		report = protocol.NewReport(id)
	case protocol.Snapshot:
		if !report.Valid(id) {
			return false
		}
	default:
		return false
	}
	return machine.SendUSBInPacket(0, report[:])
}

// Run starts the T13 USB device and toggles the board's heartbeat LED.
func Run(heartbeat machine.Pin, connect func()) {
	heartbeat.Configure(machine.PinConfig{Mode: machine.PinOutput})
	usb.VendorID = protocol.VendorID
	usb.ProductID = protocol.ProductID
	usb.Product = protocol.Product
	machine.ConfigureUSBEndpoint(descriptors, []usb.EndpointConfig{
		{Index: protocol.BulkOut, Type: usb.ENDPOINT_TYPE_BULK, RxHandler: receive},
	}, []usb.SetupConfig{
		{Index: 0, Handler: setup},
	})
	connect()

	for on := true; ; on = !on {
		heartbeat.Set(on)
		time.Sleep(500 * time.Millisecond)
	}
}
