//go:build rp2350 && serial.usb

package main

import "device/rp"

func address() byte { return byte(rp.USB.ADDR_ENDP.Get() & 0x7f) }

func controllerDefault() bool {
	return address() == 0 && !rp.USB.SIE_STATUS.HasBits(rp.USB_SIE_STATUS_BUS_RESET)
}
