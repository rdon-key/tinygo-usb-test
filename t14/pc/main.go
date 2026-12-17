package main

import (
	"bytes"
	"cdctest/t14/internal/protocol"
	"context"
	"encoding/binary"
	"encoding/csv"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"runtime"
	"strconv"
	"syscall"
	"time"
)

const (
	maxCount     = 100
	maxTimeout   = 5000
	callDeadline = 20 * time.Second
)

type options struct {
	mode, out                                          string
	board, mcu, tinygoCommit, firmwareSHA256, revision string
	count, bus, address                                int
	vid, pid, timeout                                  uint
}

type result struct {
	rc               int
	expected, actual string
	detail           string
	outcome          string
}

type runLog struct {
	opts      options
	path      string
	csv       *csv.Writer
	start     time.Time
	target    string
	iteration int
	phase     string
	passed    int
}

func main() {
	os.Exit(run())
}

func run() int {
	opts := options{}
	flag.StringVar(&opts.mode, "mode", "baseline", "baseline, same, cycle, or reset")
	flag.StringVar(&opts.out, "out", "results", "CSV output directory")
	flag.StringVar(&opts.board, "board", "", "board name (operator supplied)")
	flag.StringVar(&opts.mcu, "mcu", "", "MCU name (operator supplied)")
	flag.StringVar(&opts.tinygoCommit, "tinygo-commit", "", "TinyGo source commit ID (operator supplied)")
	flag.StringVar(&opts.firmwareSHA256, "firmware-sha256", "", "flashed firmware SHA-256 (operator supplied)")
	flag.StringVar(&opts.revision, "revision", "", "before or after fix (operator supplied)")
	flag.IntVar(&opts.count, "count", 1, "iterations (1 to 100)")
	flag.IntVar(&opts.bus, "bus", 0, "USB bus in decimal (requires -address)")
	flag.IntVar(&opts.address, "address", 0, "USB device address in decimal (requires -bus)")
	flag.UintVar(&opts.vid, "vid", protocol.VendorID, "USB VID (decimal or 0x hex)")
	flag.UintVar(&opts.pid, "pid", protocol.ProductID, "USB PID (decimal or 0x hex)")
	flag.UintVar(&opts.timeout, "timeout-ms", 1000, "per transfer timeout (1 to 5000 ms)")
	version := flag.Bool("version", false, "print host and libusb versions")
	checkArgs := flag.Bool("check-args", false, "validate options without opening USB")
	flag.Parse()
	if *version && flag.NArg() == 0 {
		fmt.Printf("T14 %s/%s %s libusb %s\n", runtime.GOOS, runtime.GOARCH, runtime.Version(), libusbVersion())
		return 0
	}
	if !opts.valid() {
		flag.Usage()
		return 2
	}
	if *checkArgs {
		return 0
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := os.MkdirAll(opts.out, 0755); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	f, err := os.CreateTemp(opts.out, "t14-"+opts.mode+"-"+time.Now().UTC().Format("20060102T150405")+"-*.csv")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	defer f.Close()

	log := runLog{opts: opts, path: f.Name(), csv: csv.NewWriter(f), start: time.Now(), phase: "setup"}
	log.write([]string{"timestamp_utc", "run_start_utc", "board", "board_source", "mcu", "tinygo_commit", "firmware_sha256", "revision", "metadata_source", "mode", "vid_pid", "bus_address", "iteration", "phase", "operation",
		"outcome", "libusb_rc", "libusb_result", "expected_bytes", "actual_bytes", "elapsed_ms", "detail"})
	fmt.Printf("T14 USB configuration and endpoint transfers | %s/%s %s libusb %s\n",
		runtime.GOOS, runtime.GOARCH, runtime.Version(), libusbVersion())
	fmt.Printf("Mode %s | VID:PID %04x:%04x | requested %d | transfer timeout %d ms\n",
		opts.mode, opts.vid, opts.pid, opts.count, opts.timeout)
	log.record("run_start", "BEGIN", "", "", result{detail: fmt.Sprintf("requested=%d timeout_ms=%d", opts.count, opts.timeout)})

	outcome := log.exercise(ctx)
	log.summary(outcome)
	if outcome == "PASS" {
		return 0
	}
	if outcome == "ABORTED" {
		return 130
	}
	return 1
}

func (o options) valid() bool {
	switch o.mode {
	case "baseline", "same", "cycle", "reset":
	default:
		return false
	}
	return flag.NArg() == 0 && o.vid > 0 && o.vid <= 0xffff && o.pid > 0 && o.pid <= 0xffff &&
		(o.revision == "" || o.revision == "before" || o.revision == "after") &&
		validHex(o.tinygoCommit, 40) && validHex(o.firmwareSHA256, 64) &&
		o.count > 0 && o.count <= maxCount && o.timeout > 0 && o.timeout <= maxTimeout &&
		o.bus >= 0 && o.bus <= 255 && o.address >= 0 && o.address <= 127 && (o.bus == 0) == (o.address == 0)
}

func validHex(value string, length int) bool {
	if value == "" {
		return true
	}
	if len(value) != length {
		return false
	}
	for _, c := range value {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F') {
			return false
		}
	}
	return true
}

func (l *runLog) write(row []string) {
	l.csv.Write(row)
	l.csv.Flush()
	if err := l.csv.Error(); err != nil {
		fmt.Fprintf(os.Stderr, "CSV %s: %v\n", l.path, err)
		os.Exit(2)
	}
}

func (l *runLog) record(op, status, rc, elapsed string, r result) {
	name := ""
	if rc != "" {
		name = usbErrorName(r.rc)
	}
	boardSource, metadataSource := "unprovided", "unprovided"
	if l.opts.board != "" {
		boardSource = "manual"
	}
	if l.opts.board != "" || l.opts.mcu != "" || l.opts.tinygoCommit != "" || l.opts.firmwareSHA256 != "" || l.opts.revision != "" {
		metadataSource = "manual"
	}
	l.write([]string{time.Now().UTC().Format(time.RFC3339Nano), l.start.UTC().Format(time.RFC3339Nano),
		l.opts.board, boardSource, l.opts.mcu, l.opts.tinygoCommit, l.opts.firmwareSHA256, l.opts.revision, metadataSource, l.opts.mode,
		fmt.Sprintf("%04x:%04x", l.opts.vid, l.opts.pid), l.target, strconv.Itoa(l.iteration),
		l.phase, op, status, rc, name, r.expected, r.actual, elapsed, r.detail})
}

func milliseconds(d time.Duration) string {
	return strconv.FormatInt(d.Milliseconds(), 10)
}

func (l *runLog) summary(outcome string) {
	duration := time.Since(l.start)
	failed, timedOut, aborted := 0, 0, 0
	switch outcome {
	case "FAIL":
		failed = 1
	case "TIMEOUT":
		timedOut = 1
	case "ABORTED":
		aborted = 1
	}
	completed := l.passed
	if l.iteration > 0 {
		completed += failed + timedOut
	}
	failureRate := "n/a"
	if completed > 0 {
		failureRate = fmt.Sprintf("%.2f%%", 100*float64(completed-l.passed)/float64(completed))
	}
	detail := fmt.Sprintf("PASS=%d FAIL=%d TIMEOUT=%d ABORTED=%d completed=%d requested=%d failure_rate=%s (denominator: completed iterations)",
		l.passed, failed, timedOut, aborted, completed, l.opts.count, failureRate)
	l.record("run_end", outcome, "", milliseconds(duration), result{detail: detail})
	fmt.Printf("RESULT %s | %s\nStart %s | End %s | Duration %s\nCSV %s\n",
		outcome, detail, l.start.UTC().Format(time.RFC3339Nano), time.Now().UTC().Format(time.RFC3339Nano),
		duration.Round(time.Millisecond), l.path)
}

func (l *runLog) step(ctx context.Context, op string, fn func() result) string {
	if ctx.Err() != nil {
		l.record(op, "ABORTED", "", "", result{detail: "signal received before operation"})
		return "ABORTED"
	}
	start := time.Now()
	l.record(op, "BEGIN", "", "", result{})
	timer := time.AfterFunc(callDeadline, func() {
		status := "TIMEOUT"
		if ctx.Err() != nil {
			status = "ABORTED"
		}
		l.record(op, status, "", milliseconds(time.Since(start)), result{detail: "operation did not return within 20 seconds"})
		fmt.Fprintf(os.Stderr, "%s %s %s\n", status, l.phase, op)
		l.summary(status)
		os.Exit(1)
	})
	r := fn()
	if !timer.Stop() {
		select {}
	}
	if r.outcome == "" {
		switch {
		case r.rc == -7:
			r.outcome = "TIMEOUT"
		case r.rc < 0:
			r.outcome = "FAIL"
		default:
			r.outcome = "OK"
		}
	}
	if ctx.Err() != nil {
		r.outcome = "ABORTED"
	}
	rc := strconv.Itoa(r.rc)
	if r.rc == noReturnCode {
		rc = ""
	}
	l.record(op, r.outcome, rc, milliseconds(time.Since(start)), r)
	if r.outcome != "OK" {
		fmt.Fprintf(os.Stderr, "  %s %s %s rc=%s expected=%s actual=%s %s\n",
			r.outcome, l.phase, op, rc, r.expected, r.actual, r.detail)
	}
	return r.outcome
}

const noReturnCode = 1 << 30

func (l *runLog) exercise(ctx context.Context) string {
	var dev *usbDevice
	status := l.step(ctx, "open and check descriptors", func() result {
		var err error
		dev, err = openDevice(uint16(l.opts.vid), uint16(l.opts.pid), l.opts.bus, l.opts.address)
		if err != nil {
			rc := noReturnCode
			var usbErr usbError
			if errors.As(err, &usbErr) {
				rc = usbErr.rc
			}
			outcome := "FAIL"
			if rc == -7 {
				outcome = "TIMEOUT"
			}
			return result{rc: rc, outcome: outcome, detail: err.Error()}
		}
		return result{rc: 0}
	})
	if dev != nil {
		defer dev.close()
	}
	if status != "OK" {
		return status
	}
	l.target = fmt.Sprintf("%03d/%03d", dev.bus, dev.address)
	status = l.step(ctx, "GET_DESCRIPTOR product", func() result {
		rc, product := dev.product(l.opts.timeout)
		return result{rc: rc, actual: strconv.Itoa(max(0, rc)), detail: fmt.Sprintf("product=%q", product),
			outcome: check(rc, product == protocol.Product)}
	})
	if status != "OK" {
		return status
	}

	if l.opts.mode != "baseline" {
		l.phase = "pre-transition"
		if status = l.verify(ctx, dev); status != "OK" {
			return status
		}
		fmt.Println("Pre-transition transfer PASS")
	}
	for i := 1; i <= l.opts.count; i++ {
		l.iteration = i
		start := time.Now()
		l.phase = "baseline"
		status = l.transition(ctx, dev)
		if status == "OK" {
			status = l.verify(ctx, dev)
		}
		if status == "OK" {
			l.passed++
			status = "PASS"
		}
		fmt.Printf("[%d/%d] %s %s\n", i, l.opts.count, status, time.Since(start).Round(time.Millisecond))
		l.record("iteration_end", status, "", milliseconds(time.Since(start)), result{})
		if status != "PASS" {
			return status
		}
	}
	return "PASS"
}

func check(rc int, matches bool) string {
	if rc >= 0 && !matches {
		return "FAIL"
	}
	return ""
}

func (l *runLog) getConfig(ctx context.Context, dev *usbDevice, expected byte) string {
	return l.step(ctx, fmt.Sprintf("GET_CONFIGURATION expect %d", expected), func() result {
		rc, value := dev.configuration(l.opts.timeout)
		detail := ""
		if rc == 1 {
			detail = fmt.Sprintf("device_configuration=%d", value)
		}
		return result{rc: rc, expected: "1", actual: strconv.Itoa(max(0, rc)), detail: detail,
			outcome: check(rc, rc == 1 && value == expected)}
	})
}

func (l *runLog) transition(ctx context.Context, dev *usbDevice) string {
	switch l.opts.mode {
	case "same":
		l.phase = "configured 1 to 1"
		return l.statusCall(ctx, "libusb_set_configuration(1)", func() int { return dev.setConfiguration(1) })
	case "cycle":
		l.phase = "configured 1 to addressed 0"
		if status := l.statusCall(ctx, "libusb_set_configuration(-1) wire 0", func() int {
			return dev.setConfiguration(-1)
		}); status != "OK" {
			return status
		}
		if status := l.getConfig(ctx, dev, 0); status != "OK" {
			return status
		}
		l.phase = "addressed 0 to configured 1"
		return l.statusCall(ctx, "libusb_set_configuration(1)", func() int { return dev.setConfiguration(1) })
	case "reset":
		l.phase = "host bus reset and restore"
		return l.statusCall(ctx, "libusb_reset_device", dev.reset)
	default:
		return "OK"
	}
}

func (l *runLog) statusCall(ctx context.Context, op string, fn func() int) string {
	return l.step(ctx, op, func() result { return result{rc: fn()} })
}

func (l *runLog) verify(ctx context.Context, dev *usbDevice) string {
	if status := l.getConfig(ctx, dev, 1); status != "OK" {
		return status
	}
	if status := l.statusCall(ctx, "libusb_claim_interface(0)", dev.claim); status != "OK" {
		return status
	}
	for packet := 0; packet < 2; packet++ {
		var sent, received [protocol.PayloadSize]byte
		copy(sent[:4], "T14!")
		binary.LittleEndian.PutUint64(sent[4:12], uint64(l.start.UnixNano()))
		binary.LittleEndian.PutUint32(sent[12:], uint32(l.iteration*2+packet))
		if status := l.step(ctx, "Bulk OUT 0x04", func() result {
			rc, n := dev.bulkOut(sent[:], l.opts.timeout)
			return result{rc: rc, expected: strconv.Itoa(len(sent)), actual: strconv.Itoa(n),
				detail: fmt.Sprintf("tx=%x", sent), outcome: check(rc, n == len(sent))}
		}); status != "OK" {
			return status
		}
		if status := l.step(ctx, "Interrupt IN 0x85", func() result {
			rc, n := dev.interruptIn(received[:], l.opts.timeout)
			return result{rc: rc, expected: strconv.Itoa(len(sent)), actual: strconv.Itoa(n),
				detail:  fmt.Sprintf("tx=%x rx=%x", sent, received[:min(n, len(received))]),
				outcome: check(rc, n == len(sent) && bytes.Equal(received[:], sent[:]))}
		}); status != "OK" {
			return status
		}
	}
	return l.statusCall(ctx, "libusb_release_interface(0)", dev.release)
}
