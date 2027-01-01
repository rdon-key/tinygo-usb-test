package main

import (
	"cdctest/internal/testboard"
	"machine/usb/cdc"
	"time"
)

var testUSB = cdc.USB

func showTest(on bool)    { testboard.Set(testboard.LED14, on) }
func showWaiting(on bool) { testboard.Set(testboard.LED15, on) }
func showReading(on bool) { testboard.Set(testboard.LED26, on) }
func showError()          { testboard.Set(testboard.LED27, true) }

func boardInit() {
	testboard.Init()
	go func() {
		for {
			testboard.Set(testboard.Heartbeat, true)
			time.Sleep(500 * time.Millisecond)
			testboard.Set(testboard.Heartbeat, false)
			time.Sleep(500 * time.Millisecond)
		}
	}()
}
