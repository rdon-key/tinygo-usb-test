//go:build testled && (rp2040 || rp2350 || arduino_uno_r4_wifi)

package testboard

import "machine"

const Enabled = true

func Init() {
	for _, pin := range ledPins() {
		pin.Configure(machine.PinConfig{Mode: machine.PinOutput})
		pin.Set(false)
	}
}

func InitHeartbeat() {
	ledPins()[Heartbeat].Configure(machine.PinConfig{Mode: machine.PinOutput})
}

func Set(led LED, on bool) {
	ledPins()[led].Set(on)
}
