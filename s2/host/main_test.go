package main

import (
	"bytes"
	"io"
	"testing"
	"time"
)

func TestClassify(t *testing.T) {
	for _, tc := range []struct {
		sent, received, mismatch int
		want                     string
	}{
		{20000, 20000, 0, "PASS"}, {20000, 20000, 3, "DATA CORRUPTION"}, {20000, 513, 512, "DATA LOSS"}, {20000, 20001, 0, "COUNT MISMATCH"},
	} {
		if got := classify(tc.sent, tc.received, tc.mismatch); got != tc.want {
			t.Errorf("%+v: got %s", tc, got)
		}
	}
}
func TestParseResult(t *testing.T) {
	a, b, c, e := parseResult("S2 RESULT 20000 3 128")
	if e != nil || a != 20000 || b != 3 || c != 128 {
		t.Fatalf("%d %d %d %v", a, b, c, e)
	}
	for _, s := range []string{"S2 RESULT 3 4 0", "S2 RESULT 5 -1 1", "RESULT 1 0 0", "S2 RESULT 1 0 0 extra"} {
		if _, _, _, e := parseResult(s); e == nil {
			t.Errorf("accepted %q", s)
		}
	}
}

type timeoutReader struct {
	io.Reader
	first bool
}

func (p *timeoutReader) Read(b []byte) (int, error) {
	if !p.first {
		p.first = true
		return 0, nil
	}
	return p.Reader.Read(b)
}
func TestReadLine(t *testing.T) {
	p := &timeoutReader{Reader: bytes.NewBufferString("S2 READY\n")}
	got, e := readLine(p, time.Now().Add(time.Second))
	if e != nil || got != "S2 READY" {
		t.Fatalf("%q %v", got, e)
	}
}
func TestWriteAll(t *testing.T) {
	var b bytes.Buffer
	n, e := writeAll(&b, []byte("S2 0020\n"), time.Now().Add(time.Second))
	if n != 8 || e != nil || b.String() != "S2 0020\n" {
		t.Fatalf("%d %v %q", n, e, b.String())
	}
}
