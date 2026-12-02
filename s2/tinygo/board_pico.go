//go:build pico

package main

import "machine/usb/cdc"

func testPort() serialPort { return cdc.USB }
