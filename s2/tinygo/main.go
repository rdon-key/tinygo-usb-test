package main

import (
	"fmt"
	"runtime"
	"time"
)

type serialPort interface {
	ReadByte() (byte, error)
	Buffered() int
	Write([]byte) (int, error)
}

const seed uint32 = 0x12345678

const captureCapacity = 65536

var capture [captureCapacity]byte

func next(s *uint32) byte {
	x := *s
	x ^= x << 13
	x ^= x >> 17
	x ^= x << 5
	*s = x
	return byte(x)
}

func readWait(p serialPort) byte {
	for {
		p.Buffered()
		if b, err := p.ReadByte(); err == nil {
			return b
		}
		runtime.Gosched()
	}
}

func send(p serialPort, s string) bool {
	b := []byte(s)
	for len(b) > 0 {
		n, err := p.Write(b)
		if err != nil || n <= 0 || n > len(b) {
			return false
		}
		b = b[n:]
	}
	return true
}

func main() {
	p := testPort()
	// The host sends a small command before the stress payload.
	// A single run per reset prevents old bytes contaminating the next run.
	var cmd [8]byte
	for i := range cmd {
		cmd[i] = readWait(p)
	}
	if string(cmd[:3]) != "S2 " || cmd[7] != '\n' {
		return
	}
	pause := 0
	for _, b := range cmd[3:7] {
		if b < '0' || b > '9' {
			return
		}
		pause = pause*10 + int(b-'0')
	}
	if !send(p, "S2 READY\n") {
		return
	}

	// Receive one byte, then let the hardware/driver accumulate data.
	state := seed
	count, mismatch := 1, 0
	first := readWait(p)
	capture[0] = first
	if first != next(&state) {
		mismatch++
	}
	if pause != 0 {
		time.Sleep(time.Duration(pause) * time.Millisecond)
	}
	// Sample occupancy once. On S3 dev Buffered also moves FIFO data.
	buffered := p.Buffered()

	// No logging, no extra goroutines, and no per-byte time reads on the
	// hot path. Buffered is needed to drive the S3 dev receive path.
	start := time.Now()
	var idleStart time.Time
	idle := false
	for {
		b, err := p.ReadByte()
		if err == nil {
			if count < len(capture) {
				capture[count] = b
			}
			if b != next(&state) {
				mismatch++
			}
			count++
			idle = false
			if count&255 == 0 && time.Since(start) >= 10*time.Second {
				break
			}
			continue
		}
		available := p.Buffered()
		now := time.Now()
		if now.Sub(start) >= 10*time.Second {
			break
		}
		if available > 0 {
			idle = false
			continue
		}
		if !idle {
			idleStart = now
			idle = true
		}
		if now.Sub(idleStart) >= 2*time.Second {
			break
		}
		runtime.Gosched()
	}
	send(p, fmt.Sprintf("S2 RESULT %d %d %d\n", count, mismatch, buffered))
	// Optional, explicitly requested binary frame follows the text result.
	var request [8]byte
	for i := range request {
		request[i] = readWait(p)
	}
	if string(request[:]) == "S2 DATA\n" {
		n := count
		if n > len(capture) {
			n = len(capture)
		}
		if send(p, fmt.Sprintf("S2 DATA %d %d\n", n, count-n)) {
			data := capture[:n]
			for len(data) > 0 {
				written, err := p.Write(data)
				if err != nil || written <= 0 || written > len(data) {
					break
				}
				data = data[written:]
			}
		}
	}
	for {
		time.Sleep(time.Second)
	}
}
