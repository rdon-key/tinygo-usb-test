package main

import (
	"encoding/binary"
	"io"
	"strings"
	"testing"
)

func TestCDCResetTarget(t *testing.T) {
	for _, tc := range []struct {
		target, scheduler string
		want              bool
	}{
		{"pico", "tasks", false}, {"pico", "cores", true},
		{"pico2", "tasks", false}, {"pico2", "cores", true},
		{"arduino-uno-r4-wifi", "tasks", false}, {"arduino-uno-r4-wifi", "cores", false},
	} {
		m := manifest{Target: tc.target, Scheduler: tc.scheduler}
		if got := m.supportsCDCReset(); got != tc.want {
			t.Errorf("%s/%s supports CDC reset = %v, want %v", tc.target, tc.scheduler, got, tc.want)
		}
	}
}

func TestOverlapNeedsCurrentUnambiguousSample(t *testing.T) {
	normal := []check{{Name: "normal reset", Result: pass}}
	for _, tc := range []struct {
		s    snapshot
		want result
	}{
		{snapshot{layout: 1, flags: 32 | 16, stopCount: 1}, pass},
		{snapshot{layout: 1, flags: 32, stopCount: 1}, notTested},
		{snapshot{layout: 1, flags: 32, stopCount: 0}, notTested},
		{snapshot{layout: 1, flags: 32 | 16, stopCount: 2}, fault},
		{snapshot{layout: 1, flags: 16, stopCount: 1}, fault},
		{snapshot{layout: 1, flags: 32 | 16, stopCount: 1, state: 9}, fault},
	} {
		if got := overlapCheck(tc.s).Result; got != tc.want {
			t.Errorf("%+v: got %s, want %s", tc.s, got, tc.want)
		}
	}
	if verdict(normal) != pass || verdict(append(normal, overlapCheck(snapshot{layout: 1, flags: 32}))) != notTested {
		t.Fatal("normal checks and explicit stress checks did not yield independent verdicts")
	}
}

func TestStressEchoRetainsKnownWriterFrames(t *testing.T) {
	var want, old [16]byte
	binary.LittleEndian.PutUint64(want[:], 37)
	copy(want[8:], "after")
	copy(old[:8], want[:8])
	copy(old[8:], "CORE1 TX")
	foreign := old
	foreign[0]++
	for _, tc := range []struct {
		name     string
		input    string
		want     result
		observed int
	}{
		{"retained frames followed by echo", string(old[:]) + string(old[:]) + string(want[:]), pass, 3},
		{"foreign writer", string(foreign[:]) + string(want[:]), fail, 1},
		{"missing echo", string(old[:]), "", 2},
		{"sixteenth frame after one received before reset", strings.Repeat(string(old[:]), 16) + string(want[:]), fail, 16},
		{"fifteen frames after one received before reset", strings.Repeat(string(old[:]), 15) + string(want[:]), pass, 16},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := strings.NewReader(tc.input)
			observed := 0
			got, err := readStressEcho(want, maxWriterFrames-1, func(p []byte) (int, error) {
				return r.Read(p[:min(len(p), 3)])
			}, func([]byte) { observed++ })
			if got.Result != tc.want || observed != tc.observed ||
				(tc.want == "" && err != io.EOF) || (tc.want != "" && err != nil) {
				t.Fatalf("got %+v, err=%v, observed=%d", got, err, observed)
			}
		})
	}
}

func fixtureSnapshot(token uint64, slot byte) []byte {
	raw := make([]byte, 56)
	copy(raw, "T16\x03")
	binary.LittleEndian.PutUint64(raw[4:], token)
	raw[12], raw[17] = slot, 1
	return raw
}

func TestDecodeRejectsUnpublishedAndForeignSamples(t *testing.T) {
	raw := fixtureSnapshot(37, 1)
	if _, ok := decode(raw, 37, 1, 1); !ok {
		t.Fatal("valid sample rejected")
	}
	for _, sample := range [][]byte{make([]byte, 56), raw[:55], fixtureSnapshot(38, 1), fixtureSnapshot(37, 2)} {
		if _, ok := decode(sample, 37, 1, 1); ok {
			t.Fatalf("invalid sample accepted: %x", sample)
		}
	}
}

func TestResetChecksRequireASeed(t *testing.T) {
	before := snapshot{state: 9, layout: 1, config: 1, alt: 1, flags: 7, enables: 7}
	after := snapshot{layout: 1, stopCount: 1, words: [5]uint32{0x8800, 0x440, 0x2440, 0x8800}}
	if got := verdict(resetChecks(before, after, false)); got != pass {
		t.Fatalf("disabled buffers and EP0 diagnostics affected verdict: %s", got)
	}
	after.config = 1
	if got := verdict(resetChecks(before, after, false)); got != fail {
		t.Fatalf("old configuration survived: %s", got)
	}
	after.config, before.alt = 0, 0
	if got := verdict(resetChecks(before, after, false)); got != notTested {
		t.Fatalf("unseeded alternate reported as %s", got)
	}
	if got := verdict([]check{{Result: fail}, {Result: fault}}); got != fail {
		t.Fatalf("transport error erased measured failure: %s", got)
	}
}

func TestRA4M1NormalWithoutWireDATA0(t *testing.T) {
	before := snapshot{state: 3, layout: 2, config: 1, alt: 1, flags: 7, words: [5]uint32{0x600048}}
	sample := snapshot{state: 1, layout: 2, stopCount: 1, words: [5]uint32{0x00010000}}
	after := snapshot{state: 3, layout: 2, config: 1, flags: 1, words: before.words}
	tr := trial{checks: resetChecks(before, sample, false)}
	tr.reconfigured(after, manifest{Target: "arduino-uno-r4-wifi"}, before, true)
	if verdict(tr.checks) != pass || !strings.Contains(strings.Join(tr.notes, "\n"), "DATA0") {
		t.Fatalf("RA4M1 state was not separated from wire diagnostics: %+v, %q", tr.checks, tr.notes)
	}
	bad := trial{}
	after.state = 0
	bad.reconfigured(after, manifest{Target: "arduino-uno-r4-wifi"}, before, true)
	if verdict(bad.checks) != fault {
		t.Fatalf("RA4M1 class-start in an invalid DVSQ was accepted: %+v", bad.checks)
	}
	sample.words[0] |= 1 << (16 + 3)
	if got := verdict(resetChecks(before, sample, false)); got != fail {
		t.Fatalf("lingering data pipe interrupt was not rejected: %s", got)
	}
	sample.words[0] = 0x00010000
	for _, tc := range []struct {
		state, stops byte
		want         result
	}{{1, 0, fail}, {1, 2, fault}, {2, 0, fault}} {
		sample.state, sample.stopCount = tc.state, tc.stops
		if got := verdict(resetChecks(before, sample, false)); got != tc.want {
			t.Errorf("state %d, stops %d: got %s, want %s", tc.state, tc.stops, got, tc.want)
		}
	}
}

func TestRepeatAfterUnobservedOverlap(t *testing.T) {
	tr := trial{stress: true, writerIdle: true, recovered: true, checks: []check{{Name: overlapName, Result: notTested}}}
	if !tr.canRepeat(notTested) {
		t.Fatal("recovered trial with no overlap cannot repeat")
	}
	for _, edit := range []func(*trial){
		func(tr *trial) { tr.writerIdle = false },
		func(tr *trial) { tr.recovered = false },
		func(tr *trial) { tr.stress = false },
		func(tr *trial) { tr.checks = append(tr.checks, check{Name: "configuration", Result: notTested}) },
	} {
		next := tr
		edit(&next)
		if next.canRepeat(notTested) {
			t.Fatalf("accepted unsatisfied repeat conditions: %+v", next)
		}
	}
	if tr.canRepeat(fail) || tr.canRepeat(timeout) || tr.canRepeat(fault) || tr.canRepeat(aborted) {
		t.Fatal("an error, failure or abort cannot repeat")
	}
}

func TestInvalidResultIsError(t *testing.T) {
	for _, bad := range []result{"", "UNKNOWN"} {
		if verdict([]check{{Result: pass}, {Result: bad}}) != fault {
			t.Fatalf("unrecognized %q was accepted", bad)
		}
	}
}

func TestWriterReport(t *testing.T) {
	raw := make([]byte, 56)
	copy(raw[:4], "T16W")
	binary.LittleEndian.PutUint64(raw[4:], 37)
	raw[12], raw[13], raw[14] = 1, 2, 32
	if w, ok := decodeWriterReport(raw, 37); !ok || w.check(1).Result != pass {
		t.Fatalf("valid report rejected: %+v", w)
	}
	raw[14], raw[16] = 21, 3
	copy(raw[24:], "fixture error")
	if w, ok := decodeWriterReport(raw, 37); !ok || w.check(1).Result != fail || w.errorText != "fixture error" {
		t.Fatalf("short Write with error was not detected: %+v", w)
	}
	if _, ok := decodeWriterReport(raw, 38); ok {
		t.Fatal("accepted foreign writer report")
	}
}
