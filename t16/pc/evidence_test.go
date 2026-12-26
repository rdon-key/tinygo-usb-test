package main

import (
	"context"
	"encoding/binary"
	"errors"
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
	w := writerReport{idle: true, started: true, stopped: true, startTick: 10, stopTick: 20, endTick: 30}
	for _, tc := range []struct {
		s    snapshot
		w    writerReport
		want result
	}{
		{snapshot{layout: 1, flags: 32 | 16, stopCount: 1}, w, pass},
		{snapshot{layout: 1, flags: 32, stopCount: 1}, w, notTested},
		{snapshot{layout: 1, flags: 32, stopCount: 0}, w, notTested},
		{snapshot{layout: 1, flags: 32 | 16, stopCount: 2}, w, fault},
		{snapshot{layout: 1, flags: 16, stopCount: 1}, w, fault},
		{snapshot{layout: 1, flags: 32 | 16, stopCount: 1, state: 9}, w, fault},
		{snapshot{layout: 1, flags: 32 | 16, stopCount: 1}, writerReport{}, fault},
		{snapshot{layout: 1, flags: 32 | 16, stopCount: 1}, writerReport{idle: true, started: true, stopped: true, startTick: 10, stopTick: 31, endTick: 30}, notTested},
	} {
		if got := overlapCheck(tc.s, tc.w).Result; got != tc.want {
			t.Errorf("%+v: got %s, want %s", tc.s, got, tc.want)
		}
	}
	if !tickWithin(^uint32(0)-5, 1, 10) {
		t.Fatal("32-bit device tick wrap rejected")
	}
	if verdict(normal) != pass || verdict(append(normal, overlapCheck(snapshot{layout: 1, flags: 32}, w))) != notTested {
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
		name  string
		input string
		chunk int
		want  result
	}{
		{"three retained frames and echo in a full USB packet", strings.Repeat(string(old[:]), 3) + string(want[:]), 64, pass},
		{"split frames with residual bytes between transfers", string(old[:]) + string(old[:]) + string(want[:]), 19, pass},
		{"foreign writer", string(foreign[:]) + string(want[:]), 64, fail},
		{"missing echo", string(old[:]), 64, ""},
		{"extra frame after echo", string(want[:]) + string(old[:]), 64, fail},
		{"unknown tail after echo", string(want[:]) + "?", 64, fail},
		{"more than the bounded writer payload", strings.Repeat(string(old[:]), maxWriterFrames) + string(want[:]), 64, fail},
		{"the bounded writer payload", strings.Repeat(string(old[:]), maxWriterFrames-1) + string(want[:]), 64, pass},
	} {
		t.Run(tc.name, func(t *testing.T) {
			input := strings.NewReader(tc.input)
			var observed strings.Builder
			r := &cdcFrameReader{
				read:    func(p *[cdcBulkInPacketSize]byte) (int, error) { return input.Read(p[:tc.chunk]) },
				observe: func(b []byte) { observed.Write(b) },
			}
			got, err := readCDCEcho(want, maxWriterFrames-1, r)
			if got.Result != tc.want || observed.String() != tc.input[:len(tc.input)-input.Len()] ||
				(tc.want == "" && err != io.EOF) || (tc.want != "" && err != nil) {
				t.Fatalf("got %+v, err=%v, observed=%x", got, err, observed.String())
			}
		})
	}
}

func TestDrainWriterWhileWriteActive(t *testing.T) {
	var old [cdcFrameSize]byte
	binary.LittleEndian.PutUint64(old[:], 37)
	copy(old[8:], "CORE1 TX")
	var echo [cdcFrameSize]byte
	binary.LittleEndian.PutUint64(echo[:], 37)
	copy(echo[8:], "after")
	input := strings.NewReader(strings.Repeat(string(old[:]), maxWriterFrames) + string(echo[:]))
	var observed strings.Builder
	r := &cdcFrameReader{
		read:    func(p *[cdcBulkInPacketSize]byte) (int, error) { return input.Read(p[:]) },
		observe: func(b []byte) { observed.Write(b) },
	}
	status := func() (writerReport, error) {
		if observed.Len() < cdcBulkInPacketSize {
			return writerReport{active: true, started: true}, nil
		}
		return writerReport{idle: true, started: true, stopped: true, calls: 1, bytes: maxWriterFrames * cdcFrameSize}, nil
	}
	w, count, err := readUntilWriterReturns(37, r, status)
	if err != nil || !w.idle || count != 1 || len(r.pending) != 3*cdcFrameSize {
		t.Fatalf("writer drain: report=%+v frames=%d pending=%d err=%v", w, count, len(r.pending), err)
	}
	c, err := readCDCEcho(echo, maxWriterFrames-count, r)
	if err != nil || c.Result != pass || input.Len() != 0 {
		t.Fatalf("writer remainder and echo: %+v err=%v remaining=%d", c, err, input.Len())
	}
	foreign := old
	foreign[0]++
	input = strings.NewReader(string(foreign[:]))
	r = &cdcFrameReader{read: func(p *[cdcBulkInPacketSize]byte) (int, error) { return input.Read(p[:]) }, observe: func([]byte) {}}
	_, _, err = readUntilWriterReturns(37, r, func() (writerReport, error) { return writerReport{active: true}, nil })
	var bad unexpectedWriterFrame
	if !errors.As(err, &bad) {
		t.Fatalf("unknown old data was accepted: %v", err)
	}
	_, _, err = readUntilWriterReturns(37, r, func() (writerReport, error) { return writerReport{}, context.DeadlineExceeded })
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("bounded deadline was lost: %v", err)
	}
	input = strings.NewReader(strings.Repeat(string(old[:]), maxWriterFrames))
	r = &cdcFrameReader{read: func(p *[cdcBulkInPacketSize]byte) (int, error) { return input.Read(p[:7]) }, observe: func([]byte) {}}
	statusCalls := 0
	_, count, err = readUntilWriterReturns(37, r, func() (writerReport, error) {
		statusCalls++
		if statusCalls > maxWriterFrames+1 {
			return writerReport{}, context.DeadlineExceeded
		}
		return writerReport{active: true}, nil
	})
	if !errors.Is(err, context.DeadlineExceeded) || count != maxWriterFrames || input.Len() != 0 {
		t.Fatalf("bounded writer stream: frames=%d remaining=%d err=%v", count, input.Len(), err)
	}
}

func TestCDCReaderReportsPartialTransferOnError(t *testing.T) {
	var observed strings.Builder
	calls := 0
	r := &cdcFrameReader{
		read: func(p *[cdcBulkInPacketSize]byte) (int, error) {
			calls++
			switch calls {
			case 1:
				return 0, nil // Zero-length USB transfer.
			case 2:
				return copy(p[:], "partial"), nil
			default:
				return copy(p[:], " tail"), io.ErrUnexpectedEOF
			}
		},
		observe: func(b []byte) { observed.Write(b) },
	}
	if _, err := r.next(); err != io.ErrUnexpectedEOF || observed.String() != "partial tail" {
		t.Fatalf("err=%v, observed=%q", err, observed.String())
	}
}

func TestCDCInPacketSizeMatchesFixture(t *testing.T) {
	raw := []byte{
		9, 2, 0, 0, 3, 1, 0, 0xa0, 50,
		9, 4, 0, 0, 1, 2, 0, 0, 0,
		7, 5, 0x81, 3, 8, 0, 0,
		9, 4, 1, 0, 2, 10, 0, 0, 0,
		7, 5, 0x02, 2, 64, 0, 0,
		7, 5, 0x82, 2, 64, 0, 0,
		9, 4, 2, 0, 0, 0xff, 0, 0, 0,
		9, 4, 2, 1, 0, 0xff, 0, 0, 0,
	}
	binary.LittleEndian.PutUint16(raw[2:], uint16(len(raw)))
	if !validDescriptor(raw) {
		t.Fatal("64-byte IN endpoint rejected")
	}
	raw[9+9+7+9+7+4] = 16
	if validDescriptor(raw) {
		t.Fatal("unverified IN packet size accepted")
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

func TestBulkPIDPreconditionAndStrictResetCheck(t *testing.T) {
	if maxPIDSeedEchoes != 2 {
		t.Fatalf("unbounded or changed PID seed limit: %d", maxPIDSeedEchoes)
	}
	for _, tc := range []struct {
		pid  byte
		want bool
	}{{0x07, false}, {0x17, true}, {0x27, true}, {0x37, true}} {
		if got := bulkPIDSeeded(snapshot{pid: tc.pid}); got != tc.want {
			t.Errorf("bulk PID %02x seeded=%t, want %t", tc.pid, got, tc.want)
		}
	}
	before := snapshot{pid: 0x07}
	post := snapshot{layout: 1, state: 9, config: 1, flags: 1, enables: 7,
		words: [5]uint32{0, 0, 0x440}, pid: 0x07}
	tr := trial{}
	tr.reconfigured(post, manifest{Target: "pico"}, before, true)
	if verdict(tr.checks) != notTested {
		t.Fatalf("unseeded PID reported as %s: %+v", verdict(tr.checks), tr.checks)
	}
	before.pid = 0x37
	post.pid = 0x17
	tr = trial{}
	tr.reconfigured(post, manifest{Target: "pico"}, before, true)
	if verdict(tr.checks) != fail {
		t.Fatalf("PID reset mismatch reported as %s: %+v", verdict(tr.checks), tr.checks)
	}
	post.pid = 0x07
	tr = trial{}
	tr.reconfigured(post, manifest{Target: "pico"}, before, true)
	if verdict(tr.checks) != pass {
		t.Fatalf("seeded PID reset reported as %s: %+v", verdict(tr.checks), tr.checks)
	}
}

func TestPIDSeedEchoUsesDistinctTrialFrame(t *testing.T) {
	token := uint64(0x12345678)
	baseline := cdcEchoPayload(token, "before")
	first := cdcEchoPayload(token, "pid-01")
	second := cdcEchoPayload(token, "pid-02")
	if baseline == first || first == second || baseline == second ||
		binary.LittleEndian.Uint64(first[:]) != token ||
		binary.LittleEndian.Uint64(second[:]) != token {
		t.Fatalf("PID seed frames are not distinct and tied to trial nonce: %x %x %x", baseline, first, second)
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
	raw[17], raw[18] = 1, 1
	binary.LittleEndian.PutUint32(raw[20:], 100)
	if w, ok := decodeWriterReport(raw, 37); !ok || !w.active || !w.started || w.idle || w.calls != 0 {
		t.Fatalf("live Write report rejected: %+v", w)
	}
	raw[17] = 0
	raw[12], raw[13], raw[18], raw[19] = 1, 1, 1, 1
	binary.LittleEndian.PutUint16(raw[14:], maxWriterFrames*cdcFrameSize)
	binary.LittleEndian.PutUint32(raw[20:], 100)
	binary.LittleEndian.PutUint32(raw[24:], 300)
	binary.LittleEndian.PutUint32(raw[28:], 200)
	if w, ok := decodeWriterReport(raw, 37); !ok || w.check().Result != pass || !tickWithin(w.startTick, w.stopTick, w.endTick) {
		t.Fatalf("valid report rejected: %+v", w)
	}
	raw[14], raw[16] = 21, 3
	copy(raw[32:], "fixture error")
	if w, ok := decodeWriterReport(raw, 37); !ok || w.check().Result != fail || w.errorText != "fixture error" {
		t.Fatalf("short Write with error was not detected: %+v", w)
	}
	if _, ok := decodeWriterReport(raw, 38); ok {
		t.Fatal("accepted foreign writer report")
	}
	raw[13] = 2
	if _, ok := decodeWriterReport(raw, 37); ok {
		t.Fatal("accepted multiple Write calls")
	}
}
