//go:build esp32s3 && !usbotg

package main

import "machine"

const captureCapacity = 65536

func testPort() serialPort { return machine.USBCDC }
