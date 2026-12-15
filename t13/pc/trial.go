package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"

	"cdctest/t13/internal/protocol"
)

var cases = [...][]byte{{1}, {63}, {64}, {0}, {64, 0}, {0, 0}, {0, 1}}
var errInvalidReport = errors.New("invalid device report")
var errUSBTimeout = errors.New("USB transfer timed out")

type trial struct {
	outcome string
	written []uint32
	report  *protocol.Report
	err     error
	stop    bool
}

type trialDevice interface {
	write(size int) (uint32, error)
	control(request byte, id uint16) (protocol.Report, uint32, error)
}

func failureOutcome(ctx context.Context, err error) string {
	switch {
	case ctx.Err() != nil:
		return "ABORTED"
	case errors.Is(err, errUSBTimeout):
		return "TIMEOUT"
	case errors.Is(err, errInvalidReport), errors.Is(err, io.ErrShortWrite):
		return "FAIL"
	default:
		return "ERROR"
	}
}

func readReport(ctx context.Context, d trialDevice, request byte, id uint16) (protocol.Report, error) {
	if err := ctx.Err(); err != nil {
		return protocol.Report{}, err
	}
	report, n, err := d.control(request, id)
	if err != nil {
		return report, err
	}
	if n != protocol.ReportSize || !report.Valid(id) || (request == protocol.Arm && report.Count() != 0) {
		return report, fmt.Errorf("%w for request 0x%02x, trial ID %d: %d bytes, buffer=%x",
			errInvalidReport, request, id, n, report)
	}
	return report, nil
}

func runTrial(ctx context.Context, d trialDevice, id uint16, want []byte) trial {
	if _, err := readReport(ctx, d, protocol.Arm, id); err != nil {
		return trial{outcome: failureOutcome(ctx, err), err: err, stop: true}
	}
	result := trial{written: make([]uint32, 0, len(want))}
	var writeErr error
	for _, length := range want {
		if err := ctx.Err(); err != nil {
			writeErr = err
			break
		}
		written, err := d.write(int(length))
		if err != nil {
			writeErr = err
			break
		}
		result.written = append(result.written, written)
		if written != uint32(length) {
			writeErr = fmt.Errorf("packet %d: wrote %d of %d bytes: %w", len(result.written), written, length, io.ErrShortWrite)
			break
		}
	}

	// RP2040 can service EP0 SETUP before a pending OUT completion in the
	// same IRQ. The first snapshot lets that IRQ finish before the final one.
	_, readErr := readReport(ctx, d, protocol.Snapshot, id)
	if readErr == nil {
		var report protocol.Report
		report, readErr = readReport(ctx, d, protocol.Snapshot, id)
		if readErr == nil {
			result.report = &report
		}
	}
	if writeErr != nil {
		result.outcome = failureOutcome(ctx, writeErr)
		result.err, result.stop = errors.Join(writeErr, readErr), true
		return result
	}
	if readErr != nil {
		result.outcome = failureOutcome(ctx, readErr)
		result.err, result.stop = readErr, true
		return result
	}
	if err := ctx.Err(); err != nil {
		result.outcome, result.err, result.stop = "ABORTED", err, true
		return result
	}
	result.outcome = "PASS"
	if int(result.report.Count()) != len(want) || !bytes.Equal(result.report.Lengths(), want) {
		result.outcome = "FAIL"
		result.err = errors.New("callback count or lengths differ from the expected sequence")
	}
	return result
}
