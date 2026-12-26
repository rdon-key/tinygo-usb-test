//go:build pico || pico2

package main

import "machine/usb/cdc"

const captureCapacity = 65536

func testPort() serialPort { return cdc.USB }
