//go:build (rp2040 || rp2350 || ra4m1) && serial.usb

package main

import (
	"encoding/binary"
	"machine"
	"machine/usb"
	"machine/usb/descriptor"
	"runtime/interrupt"
	"time"
)

// Set by the build script. All diagnostic state belongs to the USB IRQ core.
var buildID = "unidentified"

//go:extern machine.usbConfiguration
var configuration uint8

//go:extern machine.usbSetInterface
var alternate uint8

//go:extern machine.isEndpointHalt
var halted bool

//go:extern machine.isRemoteWakeUpEnabled
var wakeEnabled bool

const snapshotSize = 56
const writerReportSize = 56

var (
	token         uint64
	nextArmWord   byte
	armedUntil    time.Time
	samples       [3][snapshotSize]byte
	stopCount     byte
	writeAtStop   bool
	stressTrial   bool
	writerPending bool
	identity      [64]byte
)

// Slots 0–2 are frozen baseline, first Default sample and first class start.
func capture(slot byte) {
	var s [snapshotSize]byte
	binary.LittleEndian.PutUint64(s[4:], token)
	s[12], s[13], s[14] = slot, configuration, alternate
	if machine.USBDev.InitEndpointComplete {
		s[15] |= 1
	}
	if halted {
		s[15] |= 2
	}
	if wakeEnabled {
		s[15] |= 4
	}
	if stopCount != 0 {
		s[15] |= 8
	}
	if writeAtStop {
		s[15] |= 16
	}
	s[23] = stopCount
	if stressTrial {
		s[15] |= 32
		binary.LittleEndian.PutUint32(s[48:], workerProgress())
	}
	hardwareSnapshot(&s)
	if slot == 1 && !controllerDefault() {
		return
	}
	copy(s[:4], "T16\x03")
	samples[slot] = s
}

func stopped() {
	if !armedUntil.IsZero() && samples[1][0] == 0 && stopCount < 2 {
		if stopCount == 0 && stressTrial {
			recordWriterStop()
			writeAtStop = workerWriting()
		}
		stopCount++
	}
	if stressTrial {
		stopWorker()
	}
}

func started() {
	if samples[1][0] != 0 && samples[2][0] == 0 {
		capture(2)
	}
}

func inspect(s usb.Setup) bool {
	switch {
	case s.BmRequestType == 0x40 && s.WLength == 0 && s.BRequest >= 0x54 && s.BRequest <= 0x57:
		word := s.BRequest - 0x54
		if word == 0 {
			if workerBusy() {
				return false
			}
			token = 0
			nextArmWord = 0
			armedUntil = time.Time{}
		}
		if word != nextArmWord {
			return false
		}
		nextArmWord++
		token |= uint64(uint16(s.WValueL)|uint16(s.WValueH)<<8) << (16 * word)
		if word == 3 {
			samples = [3][snapshotSize]byte{}
			stopCount = 0
			writeAtStop = false
			stressTrial = false
			capture(0)
			armedUntil = time.Now().Add(5 * time.Second)
		}
		machine.SendZlp()
	case s.BmRequestType == 0xc0 && s.BRequest == 0x52 && s.WValueH == 0 &&
		s.WValueL < 3 && s.WLength == snapshotSize:
		machine.SendUSBInPacket(0, samples[s.WValueL][:])
	case s.BmRequestType == 0xc0 && s.BRequest == 0x51 && s.WLength == uint16(len(identity)):
		machine.SendUSBInPacket(0, identity[:])
	case hasCDCWriter && s.BmRequestType == 0x40 && s.BRequest == 0x5a &&
		s.WLength == 0 && s.WValueL == 0 && s.WValueH == 0:
		if armedUntil.IsZero() || time.Now().After(armedUntil) || stressTrial ||
			stopCount != 0 || samples[1][0] != 0 || workerBusy() {
			return false
		}
		stressTrial = true
		writerPending = true
		requestWorker()
		machine.SendZlp()
	case hasCDCWriter && s.BmRequestType == 0xc0 && s.BRequest == 0x5b &&
		s.WLength == writerReportSize && s.WValueL == 0 && s.WValueH == 0 && stressTrial:
		sendWriterReport(token)
	default:
		return false
	}
	return true
}

func main() {
	assignUSBCore()
	copy(identity[:], "T16 "+buildID)
	state := interrupt.Disable()
	machine.USBDev.Detach()
	usb.VendorID, usb.ProductID = 0xcafe, 0x5a16
	usb.Product = "USB Reset Test T16"
	desc := descriptor.CDC
	// A vendor interface with two zero-endpoint alternates supplies a legal
	// nonzero alternate without changing the CDC interface or data pipes.
	desc.Configuration = append([]byte(nil), desc.Configuration...)
	desc.Configuration[4] = 3
	desc.Configuration = append(desc.Configuration,
		9, 4, 2, 0, 0, 0xff, 0, 0, 0,
		9, 4, 2, 1, 0, 0xff, 0, 0, 0)
	desc.Configure(usb.VendorID, usb.ProductID)
	machine.ConfigureUSBEndpoint(desc, nil, []usb.SetupConfig{{
		Index: 2, Handler: inspect, StopHandler: stopped, ResetHandler: started,
	}})
	interrupt.Restore(state)
	// Allow the host to observe the detach before exposing the test descriptor.
	time.Sleep(100 * time.Millisecond)
	machine.USBDev.Attach()

	heartbeat := heartbeatPin()
	heartbeat.Configure(machine.PinConfig{Mode: machine.PinOutput})
	nextBeat := time.Now()
	high := false
	var packet [16]byte
	for {
		now := time.Now()
		state = interrupt.Disable()
		launch := writerPending
		trialToken := token
		writerPending = false
		if !armedUntil.IsZero() {
			if now.After(armedUntil) {
				armedUntil = time.Time{}
			} else if samples[1][0] == 0 && controllerDefault() {
				capture(1)
			}
		}
		interrupt.Restore(state)
		if launch {
			go runWorker(trialToken)
		}

		if !now.Before(nextBeat) {
			high = !high
			heartbeat.Set(high)
			nextBeat = now.Add(500 * time.Millisecond)
		}
		if machine.Serial.Buffered() >= len(packet) {
			valid := true
			for i := range packet {
				b, err := machine.Serial.ReadByte()
				if err != nil {
					valid = false
					break
				}
				packet[i] = b
			}
			if valid {
				machine.Serial.Write(packet[:])
			}
		}
		time.Sleep(100 * time.Microsecond)
	}
}
