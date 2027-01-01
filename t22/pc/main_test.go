package main

import (
	"bytes"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeBoard echoes data like the firmware.
type fakeBoard struct {
	mu       sync.Mutex
	out      []byte
	echoing  bool
	lastData time.Time
	seen     int
	dropAt   int // drop 64 bytes at this offset
	flipAt   int // change the byte at this offset
	stallAt  int // stop at this offset
	dropTail bool
}

func (f *fakeBoard) Read(b []byte) (int, error) {
	f.mu.Lock()
	n := copy(b, f.out)
	f.out = f.out[n:]
	f.mu.Unlock()
	if n == 0 {
		time.Sleep(time.Millisecond)
	}
	return n, nil
}

func (f *fakeBoard) Write(b []byte) (int, error) {
	time.Sleep(100 * time.Microsecond)
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.stallAt > 0 && f.seen >= f.stallAt {
		return 0, nil
	}
	if f.echoing && time.Since(f.lastData) > 2*time.Second {
		f.echoing = false
	}
	f.lastData = time.Now()
	if !f.echoing {
		if bytes.Equal(b, []byte("\nT22 0100\n")) || bytes.Equal(b, []byte("\nT22 0000\n")) {
			f.echoing = true
			f.out = append(f.out, "T22 READY\n"...)
		}
		return len(b), nil
	}
	for _, c := range b {
		at := f.seen
		f.seen++
		if f.dropAt > 0 && at >= f.dropAt && at < f.dropAt+64 || f.dropTail && at >= 1024 {
			continue
		}
		if f.flipAt > 0 && at == f.flipAt {
			c ^= 0x80
		}
		f.out = append(f.out, c)
	}
	return len(b), nil
}

func TestTrial(t *testing.T) {
	for _, tc := range []struct {
		name, result, detail string
		board                *fakeBoard
	}{
		{"pass", "PASS", "", &fakeBoard{}},
		{"lost packet", "DATA LOSS", "64 bytes missing", &fakeBoard{dropAt: 1280}},
		{"lost tail", "DATA LOSS", "at the end", &fakeBoard{dropTail: true}},
		{"changed byte", "DATA CORRUPTION", "offset 5000", &fakeBoard{flipAt: 5000}},
		{"stall", "STALL", "LED", &fakeBoard{stallAt: 2048}},
	} {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			o, err := trial(tc.board, 100, 200*time.Millisecond)
			if err != nil {
				t.Fatal(err)
			}
			if o.result != tc.result || !strings.Contains(o.detail, tc.detail) {
				t.Fatalf("got %+v, want %s %q", o, tc.result, tc.detail)
			}
		})
	}
}

// This is the loss first seen on an nRF52840 board.
func TestMissingBytes(t *testing.T) {
	b := make([]byte, 128)
	pattern(b, 1280+64)
	i := firstDiff(b, 1280)
	if i != 3 {
		t.Fatalf("first difference at %d, want 3", i)
	}
	if got := missingBytes(b[i:], 1280+3); got != 64 {
		t.Fatalf("missing %d bytes, want 64", got)
	}
}
