//go:build !scheduler.cores && serial.usb

package main

const hasCDCWriter = false

func assignUSBCore()          {}
func requestWorker()          {}
func stopWorker()             {}
func runWorker(uint64)        {}
func workerProgress() uint32  { return 0 }
func workerWriting() bool     { return false }
func workerBusy() bool        { return false }
func recordWriterStop()       {}
func sendWriterReport(uint64) {}
