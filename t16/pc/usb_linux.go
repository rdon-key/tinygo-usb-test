package main

/*
#cgo pkg-config: libusb-1.0
#include <libusb.h>
*/
import "C"

import (
	"fmt"
	"strings"
	"unsafe"
)

const transferTimeout = 1500   // milliseconds
const cdcBulkInPacketSize = 64 // Checked against the T16 endpoint descriptor.

type usbError struct {
	op   string
	code C.int
}

func (e usbError) Error() string {
	return fmt.Sprintf("%s: %s (%d)", e.op, C.GoString(C.libusb_error_name(e.code)), int(e.code))
}

type device struct {
	ctx     *C.libusb_context
	handle  *C.libusb_device_handle
	node    string
	claimed int
}

func openDevice(port string) (*device, error) {
	d := new(device)
	if rc := C.libusb_init(&d.ctx); rc < 0 {
		return nil, usbError{"libusb_init", rc}
	}
	ok := false
	defer func() {
		if !ok {
			d.close()
		}
	}()
	var list **C.libusb_device
	n := C.libusb_get_device_list(d.ctx, &list)
	if n < 0 {
		return nil, usbError{"libusb_get_device_list", C.int(n)}
	}
	defer C.libusb_free_device_list(list, 1)
	for _, candidate := range unsafe.Slice(list, int(n)) {
		var ports [7]C.uint8_t
		num := C.libusb_get_port_numbers(candidate, &ports[0], C.int(len(ports)))
		if num <= 0 {
			continue
		}
		bus := C.libusb_get_bus_number(candidate)
		parts := make([]string, int(num))
		for i := range parts {
			parts[i] = fmt.Sprint(ports[i])
		}
		if fmt.Sprintf("%d-%s", bus, strings.Join(parts, ".")) != port {
			continue
		}
		var desc C.struct_libusb_device_descriptor
		if rc := C.libusb_get_device_descriptor(candidate, &desc); rc < 0 {
			return nil, usbError{"libusb_get_device_descriptor", rc}
		}
		if desc.idVendor != 0xcafe || desc.idProduct != 0x5a16 {
			return nil, fmt.Errorf("%s has %04x:%04x, expected cafe:5a16", port, desc.idVendor, desc.idProduct)
		}
		d.node = fmt.Sprintf("/dev/bus/usb/%03d/%03d", bus, C.libusb_get_device_address(candidate))
		if rc := C.libusb_open(candidate, &d.handle); rc < 0 {
			return nil, usbError{"libusb_open " + d.node, rc}
		}
		if rc := C.libusb_set_auto_detach_kernel_driver(d.handle, 1); rc < 0 {
			return nil, usbError{"libusb_set_auto_detach_kernel_driver", rc}
		}
		for i := 0; i < 3; i++ {
			if rc := C.libusb_claim_interface(d.handle, C.int(i)); rc < 0 {
				return nil, usbError{fmt.Sprintf("libusb_claim_interface(%d)", i), rc}
			}
			d.claimed++
		}
		ok = true
		return d, nil
	}
	return nil, fmt.Errorf("no USB device at %s", port)
}

func (d *device) close() {
	if d.handle != nil {
		for i := d.claimed - 1; i >= 0; i-- {
			C.libusb_release_interface(d.handle, C.int(i))
		}
		C.libusb_close(d.handle)
	}
	C.libusb_exit(d.ctx)
}

func (d *device) reset() error {
	if rc := C.libusb_reset_device(d.handle); rc < 0 {
		return usbError{"libusb_reset_device", rc}
	}
	return nil
}

func (d *device) alternate(iface, alt int) error {
	if rc := C.libusb_set_interface_alt_setting(d.handle, C.int(iface), C.int(alt)); rc < 0 {
		return usbError{"libusb_set_interface_alt_setting", rc}
	}
	return nil
}

func (d *device) control(op string, kind, req uint8, value, index uint16, data []byte) (int, error) {
	return d.controlWithin(op, kind, req, value, index, data, transferTimeout)
}

func (d *device) controlWithin(op string, kind, req uint8, value, index uint16, data []byte, milliseconds int) (int, error) {
	rc := C.libusb_control_transfer(d.handle, C.uint8_t(kind), C.uint8_t(req),
		C.uint16_t(value), C.uint16_t(index), (*C.uchar)(unsafe.Pointer(unsafe.SliceData(data))),
		C.uint16_t(len(data)), C.uint(milliseconds))
	if rc < 0 {
		return 0, usbError{op, rc}
	}
	return int(rc), nil
}

func (d *device) bulk(ep byte, data []byte) (int, error) {
	return d.bulkWithin(ep, data, transferTimeout)
}

func (d *device) readCDC(packet *[cdcBulkInPacketSize]byte, milliseconds int) (int, error) {
	return d.bulkWithin(0x82, packet[:], milliseconds)
}

func (d *device) bulkWithin(ep byte, data []byte, milliseconds int) (int, error) {
	var n C.int
	rc := C.libusb_bulk_transfer(d.handle, C.uchar(ep), (*C.uchar)(&data[0]),
		C.int(len(data)), &n, C.uint(milliseconds))
	if rc < 0 {
		err := usbError{fmt.Sprintf("bulk 0x%02x (%d/%d bytes)", ep, n, len(data)), rc}
		if rc == C.LIBUSB_ERROR_OVERFLOW {
			// libusb does not guarantee the data or length on overflow.
			return 0, err
		}
		return int(n), err
	}
	return int(n), nil
}

func isTimeout(err error) bool {
	e, ok := err.(usbError)
	return ok && e.code == C.LIBUSB_ERROR_TIMEOUT
}

func needsReopen(err error) bool {
	e, ok := err.(usbError)
	return ok && (e.code == C.LIBUSB_ERROR_NOT_FOUND || e.code == C.LIBUSB_ERROR_NO_DEVICE)
}
