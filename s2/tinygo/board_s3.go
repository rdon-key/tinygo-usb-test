//go:build esp32s3 && !usbotg

package main

import "machine"

func testPort() serialPort { return machine.USBCDC }
