//go:build testled && (rp2040 || rp2350)

package testboard

import "machine"

func ledPins() [5]machine.Pin {
	return [5]machine.Pin{machine.GP14, machine.GP15, machine.GP26, machine.GP27, machine.GP28}
}
