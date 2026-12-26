//go:build rp2040 || rp2350

package main

import "machine"

func heartbeatPin() machine.Pin { return machine.GP28 }
