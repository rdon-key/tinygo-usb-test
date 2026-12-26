//go:build arduino_uno_r4_wifi && serial.usb

package main

import "machine/usb/cdc"

// The RA4M1 has less RAM. This only limits optional detail capture;
// received count and per-byte mismatch checks still cover the full stream.
const captureCapacity = 16 * 1024

func testPort() serialPort { return cdc.USB }
