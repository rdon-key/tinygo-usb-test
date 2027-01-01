//go:build testled && arduino_uno_r4_wifi

package testboard

import "machine"

func ledPins() [5]machine.Pin {
	return [5]machine.Pin{machine.D2, machine.D3, machine.D4, machine.D5, machine.LED}
}
