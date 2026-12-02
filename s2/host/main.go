package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"time"
)

const seed uint32 = 0x12345678

func next(s *uint32) byte {
	x := *s
	x ^= x << 13
	x ^= x >> 17
	x ^= x << 5
	*s = x
	return byte(x)
}

func writeAll(p io.Writer, b []byte, deadline time.Time) (int, error) {
	total := 0
	for total < len(b) {
		if !time.Now().Before(deadline) {
			return total, fmt.Errorf("TIMEOUT writing")
		}
		n, err := p.Write(b[total:])
		if n < 0 || n > len(b)-total {
			return total, fmt.Errorf("invalid write count")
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

// The platform backends may return 0,nil on a short read timeout.
func readLine(p io.Reader, deadline time.Time) (string, error) {
	var line []byte
	var b [1]byte
	for time.Now().Before(deadline) {
		n, err := p.Read(b[:])
		if n == 1 {
			if b[0] == '\n' {
				return string(line), nil
			}
			line = append(line, b[0])
			if len(line) > 128 {
				return "", fmt.Errorf("invalid response: line too long")
			}
		}
		if err != nil {
			return "", err
		}
		if n == 0 {
			time.Sleep(time.Millisecond)
		}
	}
	return "", fmt.Errorf("TIMEOUT waiting for response")
}

func parseResult(line string) (received, mismatch, buffered int, err error) {
	f := strings.Fields(line)
	if len(f) != 5 || f[0] != "S2" || f[1] != "RESULT" {
		return 0, 0, 0, fmt.Errorf("invalid response %q", line)
	}
	var values [3]int
	for i := range values {
		values[i], err = strconv.Atoi(f[i+2])
		if err != nil || values[i] < 0 {
			return 0, 0, 0, fmt.Errorf("invalid result %q", line)
		}
	}
	if values[1] > values[0] {
		return 0, 0, 0, fmt.Errorf("invalid mismatch count")
	}
	return values[0], values[1], values[2], nil
}

func classify(sent, received, mismatch int) string {
	switch {
	case received < sent:
		return "DATA LOSS"
	case received > sent:
		return "COUNT MISMATCH"
	case mismatch != 0:
		return "DATA CORRUPTION"
	default:
		return "PASS"
	}
}

func run() int {
	port := flag.String("port", "", "serial port: COM12 or /dev/ttyACM0")
	size := flag.Int("size", 20000, "payload size (1..1048576)")
	detail := flag.Bool("detail", false, "save and analyze received bytes (size <= 65536)")
	pause := flag.Int("pause-ms", 20, "pause after first byte (0..1000 ms)")
	flag.Parse()
	fail := func(err error) int {
		if strings.HasPrefix(err.Error(), "TIMEOUT") {
			fmt.Println("Result     : TIMEOUT (" + err.Error() + ")")
		} else {
			fmt.Println("Result     : ERROR (" + err.Error() + ")")
		}
		return 1
	}
	if !validPort(*port) || *size < 1 || *size > 1048576 || *pause < 0 || *pause > 1000 || flag.NArg() != 0 {
		return fail(fmt.Errorf("invalid arguments; see -help"))
	}
	if *detail && *size > 65536 {
		return fail(fmt.Errorf("detail capture capacity is 65536 bytes"))
	}
	fmt.Println("S2 - USB RX RingBuffer Race Reproducer")
	fmt.Printf("Port       : %s\nSize       : %d\nPause (ms) : %d\n", *port, *size, *pause)
	p, err := openPort(*port)
	if err != nil {
		return fail(err)
	}
	defer p.Close()
	// An outer watchdog bounds a stuck synchronous OS call as well.
	timer := time.AfterFunc(60*time.Second, func() { fmt.Println("Result     : TIMEOUT"); os.Exit(1) })
	defer timer.Stop()
	deadline := time.Now().Add(5 * time.Second)
	if _, err = writeAll(p, []byte(fmt.Sprintf("S2 %04d\n", *pause)), deadline); err != nil {
		return fail(err)
	}
	line, err := readLine(p, deadline)
	if err != nil {
		return fail(err)
	}
	if line != "S2 READY" {
		return fail(fmt.Errorf("invalid ready response %q", line))
	}
	data := make([]byte, *size)
	state := seed
	for i := range data {
		data[i] = next(&state)
	}
	start := time.Now()
	sent, err := writeAll(p, data, start.Add(15*time.Second))
	fmt.Printf("Sent       : %d\nWrite time : %v\n", sent, time.Since(start))
	if err != nil {
		return fail(err)
	}
	line, err = readLine(p, start.Add(20*time.Second))
	if err != nil {
		return fail(err)
	}
	received, mismatch, buffered, err := parseResult(line)
	if err != nil {
		return fail(err)
	}
	result := classify(sent, received, mismatch)
	fmt.Printf("Received   : %d\nBuffered   : %d\nMismatch   : %d\nResult     : %s\n", received, buffered, mismatch, result)
	if *detail {
		if err := getDetail(p, data[:sent], received); err != nil {
			return fail(err)
		}
	}
	if result != "PASS" {
		return 1
	}
	return 0
}

func main() { os.Exit(run()) }
