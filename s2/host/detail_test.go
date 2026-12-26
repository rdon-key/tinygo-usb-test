package main

import (
	"bytes"
	"testing"
)

func TestAnalyze(t *testing.T) {
	base := make([]byte, 1024)
	state := seed
	for i := range base {
		base[i] = next(&state)
	}
	cases := []struct {
		name     string
		received []byte
		prefix   int
		changes  int
	}{
		{"normal", append([]byte{}, base...), 1024, 0},
		{"leading loss", append([]byte{}, base[16:]...), 0, 1},
		{"middle loss", append(append([]byte{}, base[:100]...), base[120:]...), 100, 1},
		{"multiple losses", append(append(append([]byte{}, base[:100]...), base[120:300]...), base[320:]...), 100, 2},
		{"replacement", func() []byte { b := bytes.Clone(base); b[100] ^= 255; return b }(), 100, 1},
		{"duplication", append(append(append([]byte{}, base[:200]...), base[180:200]...), base[200:]...), 200, 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			a := analyze(base, tc.received)
			if a.prefix != tc.prefix || len(a.changes) != tc.changes {
				t.Fatalf("got %+v", a)
			}
		})
	}
}

func TestAnalyzeCapturedOverflow(t *testing.T) {
	sent := []byte{1, 2, 3, 4, 5}
	if a := analyzeCaptured(sent, sent[:3], 2); a.first != -1 {
		t.Fatalf("capture truncation reported as a mismatch: %+v", a)
	}
	if a := analyzeCaptured(sent, sent[:3], 0); a.first != 3 {
		t.Fatalf("actual short reception was hidden: %+v", a)
	}
}
