//go:build arduino_uno_r4_wifi || arduino_uno_r4_minima

package main

import "machine"

func heartbeatPin() machine.Pin { return machine.LED }
