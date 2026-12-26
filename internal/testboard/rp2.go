//go:build rp2040 || rp2350

package testboard

import (
	"device/rp"
	"machine"
)

const (
	LED14     = machine.GP14
	LED15     = machine.GP15
	LED26     = machine.GP26
	LED27     = machine.GP27
	Heartbeat = machine.GP28
)

func Core() uint32 { return rp.SIO.CPUID.Get() }
