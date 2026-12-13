//go:build pico || pico2

package main

import "machine/usb/cdc"

func testPort() serialPort { return cdc.USB }
