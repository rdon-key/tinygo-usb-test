//go:build (rp2040 || rp2350) && scheduler.cores && serial.usb

package main

import (
	"encoding/binary"
	"machine"
	"sync/atomic"
	"time"
)

const hasCDCWriter = true
const maxWriterFrames = 34 // 544 bytes exceeds the CDC TX ring's 512 bytes.

var workerLive, workerRequested, workerActive atomic.Bool
var workerStarted atomic.Bool
var workerCount atomic.Uint32
var writerStartTick, writerEndTick atomic.Uint32
var writerStopTick uint32 // USB IRQ owner.
var writerStopSeen bool   // USB IRQ owner.
var writerBytes uint16
var writerShort, writerError bool
var writerErrorText [32]byte
var writerReport [writerReportSize]byte // USB IRQ owner.

func assignUSBCore()         { machine.AssignCore(0) }
func workerProgress() uint32 { return workerCount.Load() }
func stopWorker()            { workerRequested.Store(false) }
func workerWriting() bool    { return workerActive.Load() }
func workerBusy() bool       { return workerLive.Load() }
func writerTick() uint32     { return uint32(time.Now().UnixNano() / 1000) }
func recordWriterStop()      { writerStopTick, writerStopSeen = writerTick(), true }

// Only the USB IRQ owner can request a worker, after verifying it is idle.
func requestWorker() {
	workerLive.Store(true)
	workerCount.Store(0)
	workerStarted.Store(false)
	writerStartTick.Store(0)
	writerEndTick.Store(0)
	writerStopTick = 0
	writerStopSeen = false
	workerRequested.Store(true)
}

// Reading the final data after workerLive becomes false synchronizes with
// the worker's final Store. No other request can start inside this IRQ.
func sendWriterReport(token uint64) {
	writerReport = [writerReportSize]byte{'T', '1', '6', 'W'}
	binary.LittleEndian.PutUint64(writerReport[4:], token)
	if workerWriting() {
		writerReport[17] = 1
	}
	if workerStarted.Load() {
		writerReport[18] = 1
	}
	if writerStopSeen {
		writerReport[19] = 1
	}
	binary.LittleEndian.PutUint32(writerReport[20:], writerStartTick.Load())
	binary.LittleEndian.PutUint32(writerReport[24:], writerEndTick.Load())
	binary.LittleEndian.PutUint32(writerReport[28:], writerStopTick)
	writerReport[13] = byte(workerProgress())
	if !workerBusy() {
		writerReport[12] = 1
		binary.LittleEndian.PutUint16(writerReport[14:], writerBytes)
		if writerShort {
			writerReport[16] |= 1
		}
		if writerError {
			writerReport[16] |= 2
		}
		copy(writerReport[32:], writerErrorText[:24])
	}
	machine.SendUSBInPacket(0, writerReport[:])
}

func runWorker(token uint64) {
	machine.AssignCore(1)
	defer workerLive.Store(false)
	writerBytes, writerShort, writerError = 0, false, false
	writerErrorText = [32]byte{}
	if !workerRequested.Load() {
		return
	}
	var payload [maxWriterFrames * 16]byte
	for i := 0; i < maxWriterFrames; i++ {
		frame := payload[i*16 : (i+1)*16]
		binary.LittleEndian.PutUint64(frame, token)
		copy(frame[8:], "CORE1 TX")
	}
	writerStartTick.Store(writerTick())
	workerStarted.Store(true)
	workerActive.Store(true)
	n, err := machine.Serial.Write(payload[:])
	workerActive.Store(false)
	writerEndTick.Store(writerTick())
	workerCount.Store(1)
	if n >= 0 && n <= len(payload) {
		writerBytes = uint16(n)
	}
	writerShort = n != len(payload)
	writerError = err != nil
	if err != nil {
		copy(writerErrorText[:], err.Error())
	}
}
