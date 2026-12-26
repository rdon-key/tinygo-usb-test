//go:build (rp2040 || rp2350) && scheduler.cores && serial.usb

package main

import (
	"encoding/binary"
	"machine"
	"sync/atomic"
	"time"
)

const hasCDCWriter = true
const maxWriterFrames = 16

var workerLive, workerRequested, workerActive atomic.Bool
var workerCount atomic.Uint32
var writerBytes uint16
var writerShort, writerError bool
var writerErrorText [32]byte
var writerReport [writerReportSize]byte // USB IRQ owner.

func assignUSBCore()         { machine.AssignCore(0) }
func workerProgress() uint32 { return workerCount.Load() }
func stopWorker()            { workerRequested.Store(false) }
func workerWriting() bool    { return workerActive.Load() }
func workerBusy() bool       { return workerLive.Load() }

// Only the USB IRQ owner can request a worker, after verifying it is idle.
func requestWorker() {
	workerLive.Store(true)
	workerCount.Store(0)
	workerRequested.Store(true)
}

// Reading the final data after workerLive becomes false synchronizes with
// the worker's final Store. No other request can start inside this IRQ.
func sendWriterReport(token uint64) {
	writerReport = [writerReportSize]byte{'T', '1', '6', 'W'}
	binary.LittleEndian.PutUint64(writerReport[4:], token)
	if !workerBusy() {
		writerReport[12] = 1
		writerReport[13] = byte(workerProgress())
		binary.LittleEndian.PutUint16(writerReport[14:], writerBytes)
		if writerShort {
			writerReport[16] |= 1
		}
		if writerError {
			writerReport[16] |= 2
		}
		copy(writerReport[24:], writerErrorText[:])
	}
	machine.SendUSBInPacket(0, writerReport[:])
}

func runWorker(token uint64) {
	machine.AssignCore(1)
	defer workerLive.Store(false)
	writerBytes, writerShort, writerError = 0, false, false
	writerErrorText = [32]byte{}
	var frame [16]byte
	binary.LittleEndian.PutUint64(frame[:], token)
	copy(frame[8:], "CORE1 TX")
	deadline := time.Now().Add(500 * time.Millisecond)
	// Limit our contribution to the 512-byte CDC TX ring even if the host
	// stops issuing IN requests. A Write already entered is not cancellable.
	for i := 0; i < maxWriterFrames && workerRequested.Load() && time.Now().Before(deadline); i++ {
		workerActive.Store(true)
		n, err := machine.Serial.Write(frame[:])
		workerActive.Store(false)
		workerCount.Add(1)
		if n >= 0 && n <= len(frame) {
			writerBytes += uint16(n)
		}
		writerShort = n != len(frame)
		writerError = err != nil
		if err != nil {
			copy(writerErrorText[:], err.Error())
		}
		if writerShort || writerError {
			return
		}
		if i+1 < maxWriterFrames {
			time.Sleep(500 * time.Microsecond)
		}
	}
}
