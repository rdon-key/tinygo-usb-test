package main

/*
#cgo pkg-config: libusb-1.0
#include <libusb.h>
*/
import "C"

import (
	"cdctest/t14/internal/protocol"
	"fmt"
	"unsafe"
)

type usbDevice struct {
	ctx          *C.libusb_context
	handle       *C.libusb_device_handle
	bus, address int
}

type usbError struct {
	op string
	rc int
}

func (e usbError) Error() string {
	return fmt.Sprintf("%s returned %d (%s)", e.op, e.rc, usbErrorName(e.rc))
}

func usbErrorName(rc int) string {
	if rc >= 0 {
		return "OK"
	}
	return C.GoString(C.libusb_error_name(C.int(rc)))
}

func libusbVersion() string {
	v := C.libusb_get_version()
	return fmt.Sprintf("%d.%d.%d", v.major, v.minor, v.micro)
}

func openDevice(vid, pid uint16, bus, address int) (*usbDevice, error) {
	d := new(usbDevice)
	if rc := int(C.libusb_init(&d.ctx)); rc < 0 {
		return nil, usbError{"libusb_init", rc}
	}
	ok := false
	defer func() {
		if !ok {
			d.close()
		}
	}()
	var list **C.libusb_device
	n := int(C.libusb_get_device_list(d.ctx, &list))
	if n < 0 {
		return nil, usbError{"libusb_get_device_list", n}
	}
	defer C.libusb_free_device_list(list, 1)

	var target *C.libusb_device
	for _, candidate := range unsafe.Slice(list, n) {
		b := int(C.libusb_get_bus_number(candidate))
		a := int(C.libusb_get_device_address(candidate))
		if bus != 0 && (b != bus || a != address) {
			continue
		}
		var desc C.struct_libusb_device_descriptor
		if C.libusb_get_device_descriptor(candidate, &desc) < 0 || uint16(desc.idVendor) != vid || uint16(desc.idProduct) != pid {
			continue
		}
		if target != nil {
			return nil, fmt.Errorf("multiple devices match %04x:%04x; specify -bus and -address", vid, pid)
		}
		if desc.bNumConfigurations != 1 || desc.bDeviceClass != 0 || desc.bcdDevice != protocol.Revision ||
			desc.iProduct == 0 || C.libusb_get_device_speed(candidate) != C.LIBUSB_SPEED_FULL {
			return nil, fmt.Errorf("%03d/%03d: unexpected T14 device descriptor or speed", b, a)
		}
		if err := checkDescriptor(candidate); err != nil {
			return nil, err
		}
		target, d.bus, d.address = candidate, b, a
	}
	if target == nil {
		return nil, fmt.Errorf("no matching T14 device %04x:%04x", vid, pid)
	}
	if rc := int(C.libusb_open(target, &d.handle)); rc < 0 {
		return nil, usbError{fmt.Sprintf("libusb_open(/dev/bus/usb/%03d/%03d)", d.bus, d.address), rc}
	}

	ok = true
	return d, nil
}

func checkDescriptor(dev *C.libusb_device) error {
	var cfg *C.struct_libusb_config_descriptor
	if rc := int(C.libusb_get_config_descriptor(dev, 0, &cfg)); rc < 0 {
		return usbError{"libusb_get_config_descriptor", rc}
	}
	defer C.libusb_free_config_descriptor(cfg)
	if cfg.bConfigurationValue != 1 || cfg.bNumInterfaces != 1 || cfg.wTotalLength != 32 {
		return fmt.Errorf("unexpected T14 configuration descriptor")
	}
	intf := cfg._interface
	if intf.num_altsetting != 1 {
		return fmt.Errorf("unexpected T14 alternate settings")
	}
	alt := intf.altsetting
	if alt.bInterfaceNumber != protocol.Interface || alt.bAlternateSetting != 0 ||
		alt.bInterfaceClass != 0xff || alt.bNumEndpoints != 2 {
		return fmt.Errorf("unexpected T14 interface descriptor")
	}
	eps := unsafe.Slice(alt.endpoint, 2)
	if eps[0].bEndpointAddress != protocol.BulkOut || eps[0].bmAttributes != C.LIBUSB_TRANSFER_TYPE_BULK ||
		eps[1].bEndpointAddress != protocol.InterruptIn || eps[1].bmAttributes != C.LIBUSB_TRANSFER_TYPE_INTERRUPT ||
		eps[0].wMaxPacketSize != protocol.PacketSize || eps[1].wMaxPacketSize != protocol.PacketSize ||
		eps[1].bInterval != 1 {
		return fmt.Errorf("unexpected T14 endpoint descriptors")
	}
	return nil
}

func (d *usbDevice) close() {
	if d.handle != nil {
		C.libusb_close(d.handle)
	}
	C.libusb_exit(d.ctx)
}

func (d *usbDevice) product(timeout uint) (int, string) {
	var desc C.struct_libusb_device_descriptor
	if rc := int(C.libusb_get_device_descriptor(C.libusb_get_device(d.handle), &desc)); rc < 0 {
		return rc, ""
	}
	// iProduct uses index 2 and US English in TinyGo's string descriptors.
	var raw [64]byte
	rc := int(C.libusb_control_transfer(d.handle, 0x80, C.LIBUSB_REQUEST_GET_DESCRIPTOR,
		C.uint16_t(C.LIBUSB_DT_STRING<<8)|C.uint16_t(desc.iProduct), 0x0409,
		(*C.uchar)(&raw[0]), C.uint16_t(len(raw)), C.uint(timeout)))
	if rc != 2+2*len(protocol.Product) || raw[0] != byte(rc) || raw[1] != C.LIBUSB_DT_STRING {
		return rc, ""
	}
	var product [len(protocol.Product)]byte
	for i := range product {
		if raw[3+2*i] != 0 {
			return rc, ""
		}
		product[i] = raw[2+2*i]
	}
	return rc, string(product[:])
}

func (d *usbDevice) configuration(timeout uint) (int, byte) {
	var value C.uchar
	rc := C.libusb_control_transfer(d.handle, 0x80, C.LIBUSB_REQUEST_GET_CONFIGURATION,
		0, 0, &value, 1, C.uint(timeout))
	return int(rc), byte(value)
}

func (d *usbDevice) setConfiguration(value int) int {
	return int(C.libusb_set_configuration(d.handle, C.int(value)))
}

func (d *usbDevice) claim() int {
	return int(C.libusb_claim_interface(d.handle, protocol.Interface))
}

func (d *usbDevice) release() int {
	return int(C.libusb_release_interface(d.handle, protocol.Interface))
}

func (d *usbDevice) reset() int {
	return int(C.libusb_reset_device(d.handle))
}

func (d *usbDevice) bulkOut(data []byte, timeout uint) (int, int) {
	var n C.int
	rc := C.libusb_bulk_transfer(d.handle, protocol.BulkOut, (*C.uchar)(&data[0]),
		C.int(len(data)), &n, C.uint(timeout))
	return int(rc), int(n)
}

func (d *usbDevice) interruptIn(data []byte, timeout uint) (int, int) {
	var n C.int
	rc := C.libusb_interrupt_transfer(d.handle, protocol.InterruptIn, (*C.uchar)(&data[0]),
		C.int(len(data)), &n, C.uint(timeout))
	return int(rc), int(n)
}
