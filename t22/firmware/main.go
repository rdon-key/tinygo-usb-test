// T22 echoes CDC data while it delays interrupts.
//
// The LED blinks from a goroutine. It stops if an interrupt handler never
// returns, so it tells a deadlock apart from a stopped transfer.
package main

import (
	"device"
	"machine"
	"machine/usb"
	"runtime"
	"runtime/interrupt"
	"runtime/volatile"
	"time"
)

const (
	maxDelayUS = 1000
	idle       = 2 * time.Second // the host waits longer between trials
)

var (
	delayLoops volatile.Register32 // 0 means no delay
	loopsPerMS uint32
)

// init runs long before the host can request the descriptors.
func init() {
	usb.VendorID, usb.ProductID = 0xcafe, 0x5a22
	usb.Product = "T22 CDC Interrupt Latency"
}

func main() {
	machine.LED.Configure(machine.PinConfig{Mode: machine.PinOutput})
	loopsPerMS = calibrate()
	go blink()
	go delayInterrupts()
	startLoad()
	for {
		delayUS := waitStart()
		machine.Serial.Write([]byte("T22 READY\n"))
		delayLoops.Set(uint32(uint64(loopsPerMS) * uint64(delayUS) / 1000))
		echo()
		delayLoops.Set(0)
	}
}

// waitStart waits for a line "T22 dddd" and returns the delay in microseconds.
func waitStart() uint32 {
	var line [8]byte
	n := 0
	for {
		if machine.Serial.Buffered() == 0 {
			runtime.Gosched()
			continue
		}
		c, err := machine.Serial.ReadByte()
		if err != nil {
			continue
		}
		if c != '\n' {
			if n < len(line) {
				line[n] = c
			}
			n++
			continue
		}
		if n == len(line) && string(line[:4]) == "T22 " {
			if us, ok := parse(line[4:]); ok {
				return us
			}
		}
		n = 0
	}
}

func parse(digits []byte) (v uint32, ok bool) {
	for _, c := range digits {
		if c < '0' || c > '9' {
			return 0, false
		}
		v = v*10 + uint32(c-'0')
	}
	return v, v <= maxDelayUS
}

// echo returns data until the host is quiet.
func echo() {
	var buf [256]byte
	last := time.Now()
	for time.Since(last) < idle {
		n := 0
		for n < len(buf) && machine.Serial.Buffered() > 0 {
			c, err := machine.Serial.ReadByte()
			if err != nil {
				break
			}
			buf[n] = c
			n++
		}
		if n > 0 {
			machine.Serial.Write(buf[:n])
			last = time.Now()
		}
		runtime.Gosched()
	}
}

func blink() {
	for {
		machine.LED.High()
		time.Sleep(200 * time.Millisecond)
		machine.LED.Low()
		time.Sleep(200 * time.Millisecond)
	}
}

func delayInterrupts() {
	for {
		if n := delayLoops.Get(); n != 0 {
			loops := jitter(n)
			state := interrupt.Disable()
			spin(loops)
			interrupt.Restore(state)
		}
		runtime.Gosched()
	}
}

// calibrate measures how many loops take one millisecond on this chip.
func calibrate() uint32 {
	const loops = 200000
	start := time.Now()
	spin(loops)
	us := uint32(time.Since(start) / time.Microsecond)
	if us == 0 {
		us = 1
	}
	return uint32(uint64(loops) * 1000 / uint64(us))
}

//go:noinline
func spin(n uint32) {
	for ; n != 0; n-- {
		device.Asm("nop")
	}
}
