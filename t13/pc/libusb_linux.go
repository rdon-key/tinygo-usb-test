package main

/*
#cgo pkg-config: libusb-1.0
#include <libusb.h>
*/
import "C"

import (
	"fmt"
	"unsafe"

	"cdctest/t13/internal/protocol"
)

const (
	interfaceNumber  = 0
	bulkTimeoutMS    = 2000
	controlTimeoutMS = 5000
)

type device struct {
	ctx    *C.libusb_context
	handle *C.libusb_device_handle
	path   string
}

func usbVersion() string {
	v := C.libusb_get_version()
	return fmt.Sprintf("%d.%d.%d.%d", v.major, v.minor, v.micro, v.nano)
}

func usbError(operation string, code C.int) error {
	name := C.GoString(C.libusb_error_name(code))
	if code == C.LIBUSB_ERROR_TIMEOUT {
		return fmt.Errorf("%s: %s: %w", operation, name, errUSBTimeout)
	}
	return fmt.Errorf("%s: %s (%d)", operation, name, code)
}

func openDevice(vid, pid uint16) (*device, error) {
	var ctx *C.libusb_context
	if rc := C.libusb_init(&ctx); rc < 0 {
		return nil, usbError("libusb_init", rc)
	}
	d, err := claimDevice(ctx, vid, pid)
	if err != nil {
		C.libusb_exit(ctx)
	}
	return d, err
}

func claimDevice(ctx *C.libusb_context, vid, pid uint16) (*device, error) {
	var list **C.libusb_device
	count := C.libusb_get_device_list(ctx, &list)
	if count < 0 {
		return nil, usbError("libusb_get_device_list", C.int(count))
	}
	defer C.libusb_free_device_list(list, 1)

	var target *C.libusb_device
	for _, dev := range unsafe.Slice(list, int(count)) {
		var desc C.struct_libusb_device_descriptor
		if rc := C.libusb_get_device_descriptor(dev, &desc); rc < 0 {
			return nil, usbError("libusb_get_device_descriptor", rc)
		}
		if uint16(desc.idVendor) != vid || uint16(desc.idProduct) != pid {
			continue
		}
		if target != nil {
			return nil, fmt.Errorf("multiple devices match %04X:%04X; connect only the target", vid, pid)
		}
		target = dev
	}
	if target == nil {
		return nil, fmt.Errorf("USB device %04X:%04X not found; check lsusb", vid, pid)
	}
	path := fmt.Sprintf("/dev/bus/usb/%03d/%03d", C.libusb_get_bus_number(target), C.libusb_get_device_address(target))
	if err := checkEndpoint(target); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}

	var handle *C.libusb_device_handle
	if rc := C.libusb_open(target, &handle); rc < 0 {
		operation := fmt.Sprintf("libusb_open(%s)", path)
		if rc == C.LIBUSB_ERROR_ACCESS {
			operation += " (read/write access to the USB device is required)"
		}
		return nil, usbError(operation, rc)
	}
	if rc := C.libusb_claim_interface(handle, interfaceNumber); rc < 0 {
		C.libusb_close(handle)
		return nil, usbError(fmt.Sprintf("libusb_claim_interface(%s, %d)", path, interfaceNumber), rc)
	}
	return &device{ctx: ctx, handle: handle, path: path}, nil
}

func checkEndpoint(dev *C.libusb_device) error {
	var config *C.struct_libusb_config_descriptor
	if rc := C.libusb_get_active_config_descriptor(dev, &config); rc < 0 {
		return usbError("libusb_get_active_config_descriptor", rc)
	}
	defer C.libusb_free_config_descriptor(config)

	for _, intf := range unsafe.Slice(config._interface, int(config.bNumInterfaces)) {
		for _, alt := range unsafe.Slice(intf.altsetting, int(intf.num_altsetting)) {
			if alt.bInterfaceNumber != interfaceNumber || alt.bAlternateSetting != 0 ||
				alt.bInterfaceClass != C.LIBUSB_CLASS_VENDOR_SPEC {
				continue
			}
			for _, ep := range unsafe.Slice(alt.endpoint, int(alt.bNumEndpoints)) {
				if ep.bEndpointAddress == protocol.BulkOut &&
					ep.bmAttributes&C.LIBUSB_TRANSFER_TYPE_MASK == C.LIBUSB_TRANSFER_TYPE_BULK &&
					ep.wMaxPacketSize == protocol.PacketSize {
					return nil
				}
			}
		}
	}
	return fmt.Errorf("expected vendor interface %d alt 0 with bulk OUT 0x%02X and max packet size %d",
		interfaceNumber, protocol.BulkOut, protocol.PacketSize)
}

func (d *device) close() {
	C.libusb_release_interface(d.handle, interfaceNumber)
	C.libusb_close(d.handle)
	C.libusb_exit(d.ctx)
}

func (d *device) write(size int) (uint32, error) {
	var data [protocol.PacketSize]byte
	var written C.int
	// Make a separate transfer even for size == 0. The nonempty buffer
	// provides a valid pointer without adding data or requesting trailing ZLPs.
	rc := C.libusb_bulk_transfer(d.handle, protocol.BulkOut, (*C.uchar)(&data[0]), C.int(size), &written, bulkTimeoutMS)
	if rc < 0 {
		return uint32(written), usbError(fmt.Sprintf("libusb_bulk_transfer(OUT 0x%02X, %d B, transferred %d B)",
			protocol.BulkOut, size, written), rc)
	}
	return uint32(written), nil
}

func (d *device) control(request byte, id uint16) (protocol.Report, uint32, error) {
	var report protocol.Report
	n := C.libusb_control_transfer(d.handle, protocol.RequestType, C.uint8_t(request), C.uint16_t(id),
		interfaceNumber, (*C.uchar)(&report[0]), protocol.ReportSize, controlTimeoutMS)
	if n < 0 {
		return report, 0, usbError(fmt.Sprintf("libusb_control_transfer(EP0 request 0x%02X, trial ID %d)", request, id), n)
	}
	return report, uint32(n), nil
}
