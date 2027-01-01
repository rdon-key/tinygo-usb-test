//go:build scheduler.cores && (rp2040 || rp2350)

package testboard

import "device/rp"

func Core() uint32 { return rp.SIO.CPUID.Get() }
