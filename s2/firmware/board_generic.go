//go:build !pico && !pico2 && !arduino_uno_r4_wifi && (!esp32s3 || usbotg)

package main

import "machine/usb/cdc"

const captureCapacity = 16 * 1024

func testPort() serialPort { return cdc.USB }
