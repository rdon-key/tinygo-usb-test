package main

import (
	"encoding/binary"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"sync/atomic"
	"time"
)

const (
	quietTime  = 2500 * time.Millisecond // longer than the firmware idle time
	stallTime  = 5 * time.Second         // shorter than the serial write timeout
	maxSkip    = 4096
	matchBytes = 32
)

// pattern fills b with the test stream at offset: big-endian 32-bit counters.
func pattern(b []byte, offset int64) {
	var word [4]byte
	for i := range b {
		at := offset + int64(i)
		binary.BigEndian.PutUint32(word[:], uint32(at/4))
		b[i] = word[at%4]
	}
}

// firstDiff returns the index of the first byte that differs from the stream
// at offset, or -1.
func firstDiff(b []byte, offset int64) int {
	want := make([]byte, len(b))
	pattern(want, offset)
	for i := range b {
		if b[i] != want[i] {
			return i
		}
	}
	return -1
}

// missingBytes returns how many bytes the stream skipped before b, or 0.
func missingBytes(b []byte, offset int64) int {
	if len(b) < matchBytes {
		return 0
	}
	for skip := 1; skip <= maxSkip; skip++ {
		if firstDiff(b, offset+int64(skip)) < 0 {
			return skip
		}
	}
	return 0
}

func writeAll(p io.Writer, b []byte, stop func() bool) (int, error) {
	total := 0
	for total < len(b) && !stop() {
		n, err := p.Write(b[total:])
		if n < 0 || n > len(b)-total {
			return total, errors.New("invalid write count")
		}
		total += n
		if err != nil {
			return total, err
		}
		if n == 0 {
			time.Sleep(time.Millisecond)
		}
	}
	return total, nil
}

// startCommand returns the line that waitStart in the firmware expects. The
// first newline ends any partial line in the firmware.
func startCommand(delayUS int) []byte {
	return []byte(fmt.Sprintf("\nT22 %04d\n", delayUS))
}

// handshake waits until the port is quiet and starts a trial.
func handshake(p io.ReadWriter, delayUS int) error {
	buf := make([]byte, 4096)
	limit := time.Now().Add(30 * time.Second)
	for last := time.Now(); time.Since(last) < quietTime; {
		n, err := p.Read(buf)
		if err != nil {
			return err
		}
		if n > 0 {
			last = time.Now()
		}
		if time.Now().After(limit) {
			return errors.New("TIMEOUT waiting for a quiet port")
		}
	}
	deadline := time.Now().Add(3 * time.Second)
	expired := func() bool { return time.Now().After(deadline) }
	if _, err := writeAll(p, startCommand(delayUS), expired); err != nil {
		return err
	}
	var line []byte
	for !expired() {
		n, err := p.Read(buf[:1])
		if err != nil {
			return err
		}
		if n == 0 {
			continue
		}
		if buf[0] != '\n' {
			line = append(line, buf[0])
			continue
		}
		if string(line) != "T22 READY" {
			return fmt.Errorf("invalid ready response %q", line)
		}
		return nil
	}
	return errors.New("TIMEOUT waiting for T22 READY")
}

type outcome struct {
	result         string
	detail         string
	sent, received int64
	elapsed        time.Duration
}

// trial sends the stream for the duration and checks the echo.
func trial(p io.ReadWriter, delayUS int, duration time.Duration) (o outcome, err error) {
	if err := handshake(p, delayUS); err != nil {
		return o, err
	}
	var sent atomic.Int64
	var stop atomic.Bool
	writeDone := make(chan error, 1)
	start := time.Now()
	go func() {
		b := make([]byte, 512)
		for time.Since(start) < duration && !stop.Load() {
			pattern(b, sent.Load())
			n, err := writeAll(p, b, stop.Load)
			sent.Add(int64(n))
			if err != nil {
				writeDone <- err
				return
			}
		}
		writeDone <- nil
	}()
	defer func() {
		stop.Store(true)
		o.sent = sent.Load()
		o.elapsed = time.Since(start)
	}()

	buf := make([]byte, 4096)
	last := time.Now()
	writing := true
	for {
		n, err := p.Read(buf)
		if err != nil {
			return o, err
		}
		if n > 0 {
			last = time.Now()
			if i := firstDiff(buf[:n], o.received); i >= 0 {
				o.received += int64(i)
				tail := append([]byte(nil), buf[i:n]...)
				for len(tail) < matchBytes && time.Since(last) < time.Second {
					n, err := p.Read(buf)
					if err != nil {
						return o, err
					}
					tail = append(tail, buf[:n]...)
				}
				if skip := missingBytes(tail, o.received); skip > 0 {
					o.result = "DATA LOSS"
					o.detail = fmt.Sprintf("%d bytes missing near offset %d", skip, o.received)
				} else {
					o.result = "DATA CORRUPTION"
					o.detail = fmt.Sprintf("offset %d: % x", o.received, tail[:min(len(tail), matchBytes)])
				}
				return o, nil
			}
			o.received += int64(n)
		}
		if writing {
			select {
			case err := <-writeDone:
				if err != nil {
					return o, err
				}
				writing = false
				last = time.Now()
			default:
			}
		}
		if !writing && o.received == sent.Load() {
			o.result = "PASS"
			return o, nil
		}
		if time.Since(last) < stallTime {
			continue
		}
		// A board that still answers only lost the end of the stream.
		if !writing && handshake(p, 0) == nil {
			o.result = "DATA LOSS"
			o.detail = fmt.Sprintf("%d bytes missing at the end", sent.Load()-o.received)
			return o, nil
		}
		o.result = "STALL"
		o.detail = "no echo; record whether the LED still blinks"
		return o, nil
	}
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func run() int {
	port := flag.String("port", "", "serial port: COM12 or /dev/ttyACM0")
	delay := flag.Int("delay-us", 100, "time with interrupts disabled (0..1000 us)")
	duration := flag.Duration("duration", 60*time.Second, "time to send (1s..1h)")
	flag.Parse()
	fail := func(err error) int {
		kind := "ERROR"
		if strings.HasPrefix(err.Error(), "TIMEOUT") {
			kind = "TIMEOUT"
		}
		fmt.Printf("Result     : %s (%v)\n", kind, err)
		return 1
	}
	if !validPort(*port) || *delay < 0 || *delay > 1000 || *duration < time.Second || *duration > time.Hour || flag.NArg() != 0 {
		return fail(errors.New("invalid arguments; see -help"))
	}
	fmt.Println("T22 - CDC Echo Under Interrupt Latency")
	fmt.Printf("Port       : %s\nDelay (us) : %d\nDuration   : %v\n", *port, *delay, *duration)
	p, err := openPort(*port)
	if err != nil {
		return fail(err)
	}
	// An outer watchdog bounds a stuck OS call as well.
	time.AfterFunc(*duration+90*time.Second, func() { fmt.Println("Result     : TIMEOUT"); os.Exit(1) })
	o, err := trial(p, *delay, *duration)
	fmt.Printf("Sent       : %d\nReceived   : %d\nTime       : %v\n", o.sent, o.received, o.elapsed.Round(time.Millisecond))
	if err != nil {
		return fail(err)
	}
	if o.detail != "" {
		fmt.Println("Detail     :", o.detail)
	}
	fmt.Println("Result     :", o.result)
	if o.result != "PASS" {
		return 1
	}
	return 0
}

// The process exit closes the port, because a write can still be blocked.
func main() { os.Exit(run()) }
