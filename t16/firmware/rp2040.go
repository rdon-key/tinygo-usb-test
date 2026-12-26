//go:build rp2040 && serial.usb

package main

import "device/rp"

func address() byte { return byte(rp.USBCTRL_REGS.ADDR_ENDP.Get() & 0x7f) }

func controllerDefault() bool {
	return address() == 0 && !rp.USBCTRL_REGS.SIE_STATUS.HasBits(rp.USBCTRL_REGS_SIE_STATUS_BUS_RESET)
}
