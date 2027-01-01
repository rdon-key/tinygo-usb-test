//go:build scheduler.cores && (esp32 || esp32s3 || esp32p4)

package testboard

import "machine"

func Core() uint32 { return uint32(machine.CurrentCore()) }
