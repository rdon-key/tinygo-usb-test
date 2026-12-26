package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/binary"
	"fmt"
	"strings"
	"time"
)

type result string

const (
	pass      result = "PASS"
	fail      result = "FAIL"
	fault     result = "ERROR"
	timeout   result = "TIMEOUT"
	aborted   result = "ABORTED"
	notTested result = "NOT_TESTED"
)

const overlapName = "CDC write/reset overlap"
const maxWriterFrames = 16

type check struct {
	Name     string
	Result   result
	Evidence string
}

// Preserve every item. A later transport fault cannot erase a measured failure.
func verdict(checks []check) result {
	for _, c := range checks {
		switch c.Result {
		case pass, fail, fault, timeout, aborted, notTested:
		default:
			return fault
		}
	}
	for _, want := range []result{aborted, fail, fault, timeout, notTested} {
		for _, c := range checks {
			if c.Result == want {
				return want
			}
		}
	}
	if len(checks) == 0 {
		return notTested
	}
	return pass
}

type trial struct {
	ctx                context.Context
	stress             bool
	d                  *device
	token              uint64
	checks             []check
	notes              []string
	started            bool
	descriptor         []byte
	writerFramesBefore int
	writerCalls        int
	writerIdle         bool
	recovered          bool
}

func (t *trial) canRepeat(r result) bool {
	if r == pass {
		return true
	}
	if r != notTested || !t.stress || !t.writerIdle || !t.recovered {
		return false
	}
	unobserved := false
	for _, c := range t.checks {
		if c.Name == overlapName && c.Result == notTested {
			unobserved = true
		} else if c.Result != pass {
			return false
		}
	}
	return unobserved
}

func (t *trial) add(name string, r result, evidence string) {
	t.checks = append(t.checks, check{name, r, evidence})
}

func (t *trial) assert(name string, ok bool, evidence string) {
	r := pass
	if !ok {
		r = fail
	}
	t.add(name, r, evidence)
}

func (t *trial) alive() bool {
	if t.ctx.Err() == nil {
		return true
	}
	t.add("interruption", aborted, t.ctx.Err().Error())
	return false
}

func (t *trial) transferError(name string, err error, stimulus bool) {
	if !t.alive() {
		return
	}
	r := fault
	if stimulus && isTimeout(err) {
		r = timeout
	}
	t.add(name, r, err.Error())
}

func (t *trial) control(name string, typ, req byte, value, index uint16, data []byte, stimulus bool) bool {
	if !t.alive() {
		return false
	}
	n, err := t.d.control(name, typ, req, value, index, data)
	if err != nil {
		t.transferError(name, err, stimulus)
		return false
	}
	if n != len(data) {
		r := fault
		if stimulus {
			r = fail
		}
		t.add(name, r, fmt.Sprintf("length %d/%d", n, len(data)))
		return false
	}
	return true
}

func (t *trial) identify(m manifest) bool {
	buf := make([]byte, 64)
	if !t.control("firmware identity", 0xc0, 0x51, 0, 2, buf, false) {
		return false
	}
	identity := strings.TrimRight(string(buf), "\x00")
	t.notes = append(t.notes, "identity="+identity+" node="+t.d.node)
	if identity != m.Test+" "+m.BuildID {
		t.add("firmware identity", fault, "manifest and device disagree")
		return false
	}
	return true
}

// Validate the fixture manifest against the actual configuration before using
// the CDC endpoints. The constants are shared with the per-MCU probes.
func (t *trial) descriptors(stimulus bool) bool {
	head := make([]byte, 9)
	if !t.control("configuration header", 0x80, 6, 0x200, 0, head, stimulus) {
		return false
	}
	n := int(binary.LittleEndian.Uint16(head[2:]))
	if n < 9 || n > 256 {
		t.add("fixture descriptors", fault, fmt.Sprintf("configuration length %d", n))
		return false
	}
	raw := make([]byte, n)
	if !t.control("configuration descriptor", 0x80, 6, 0x200, 0, raw, stimulus) {
		return false
	}
	if !bytes.Equal(head, raw[:9]) || !validDescriptor(raw) {
		t.add("fixture descriptors", fault, fmt.Sprintf("unexpected configuration %x", raw))
		return false
	}
	if stimulus && !bytes.Equal(raw, t.descriptor) {
		t.assert("reconfigured descriptor preserved", false, fmt.Sprintf("%x", raw))
		return false
	}
	t.descriptor = raw
	return true
}

func validDescriptor(raw []byte) bool {
	if len(raw) < 9 || raw[0] != 9 || raw[1] != 2 || raw[4] != 3 ||
		raw[5] != 1 || raw[7]&0x20 == 0 || int(binary.LittleEndian.Uint16(raw[2:])) != len(raw) {
		return false
	}
	var iface, alt byte = 255, 255
	var found byte
	for off := 9; off < len(raw); {
		if len(raw)-off < 2 {
			return false
		}
		n := int(raw[off])
		if n < 2 || n > len(raw)-off {
			return false
		}
		d := raw[off : off+n]
		if d[1] == 4 && n == 9 {
			iface, alt = d[2], d[3]
			switch {
			case iface == 0 && alt == 0 && d[5] == 2:
				found |= 1
			case iface == 1 && alt == 0 && d[5] == 10:
				found |= 2
			case iface == 2 && alt <= 1 && d[4] == 0 && d[5] == 255:
				found |= 4 << alt
			}
		}
		if d[1] == 5 && n >= 7 && alt == 0 {
			switch {
			case iface == 0 && d[2] == 0x81 && d[3]&3 == 3:
				found |= 16
			case iface == 1 && d[2] == 0x82 && d[3]&3 == 2:
				found |= 32
			case iface == 1 && d[2] == 0x02 && d[3]&3 == 2:
				found |= 64
			}
		}
		off += n
	}
	return found == 127
}

func (t *trial) openLines(after bool) bool {
	coding := []byte{0, 225, 0, 0, 0, 0, 8}
	got := make([]byte, 7)
	if !t.control("CDC SET_LINE_CODING", 0x21, 0x20, 0, 0, coding, after) ||
		!t.control("CDC SET_CONTROL_LINE_STATE", 0x21, 0x22, 3, 0, nil, after) ||
		!t.control("CDC GET_LINE_CODING", 0xa1, 0x21, 0, 0, got, after) {
		return false
	}
	t.assert("CDC line coding", bytes.Equal(coding, got), fmt.Sprintf("%x", got))
	return bytes.Equal(coding, got)
}

func (t *trial) echo(name string, after bool) bool {
	if !t.alive() {
		return false
	}
	var sent, reply [16]byte
	binary.LittleEndian.PutUint64(sent[:], t.token)
	copy(sent[8:], "before")
	if after {
		copy(sent[8:], "after")
	}
	n, err := t.d.bulk(0x02, sent[:])
	if err != nil {
		t.transferError(name+" OUT", err, after)
		return false
	}
	if n != len(sent) {
		t.assert(name+" OUT length", false, fmt.Sprintf("%d/%d", n, len(sent)))
		return false
	}
	if after && t.stress {
		return t.stressEcho(name, sent)
	}
	n, err = t.d.bulk(0x82, reply[:])
	t.notes = append(t.notes, fmt.Sprintf("%s sent=%x reply=%x", name, sent, reply[:n]))
	if err != nil {
		t.transferError(name+" IN", err, after)
		return false
	}
	match := n == len(reply) && sent == reply
	t.assert(name, match, fmt.Sprintf("received %d bytes", n))
	return match
}

func isWriterFrame(frame []byte, token uint64) bool {
	return len(frame) == 16 && binary.LittleEndian.Uint64(frame) == token && string(frame[8:]) == "CORE1 TX"
}

// Retain known writer frames as evidence while looking for the new echo.
// A different nonce or payload cannot satisfy the recovery check.
func readStressEcho(sent [16]byte, remainingWriterFrames int, read func([]byte) (int, error), observe func([]byte)) (check, error) {
	for old := 0; old <= remainingWriterFrames; old++ {
		var frame [16]byte
		for filled := 0; filled < len(frame); {
			n, err := read(frame[filled:])
			filled += n
			if err != nil {
				observe(frame[:filled])
				return check{}, err
			}
		}
		observe(frame[:])
		if frame == sent {
			return check{Result: pass, Evidence: fmt.Sprintf("new echo received after %d retained writer frames", old)}, nil
		}
		if !isWriterFrame(frame[:], binary.LittleEndian.Uint64(sent[:])) {
			return check{Result: fail, Evidence: fmt.Sprintf("unexpected CDC frame %x", frame)}, nil
		}
	}
	return check{Result: fail, Evidence: "received more writer frames than the trial can submit"}, nil
}

func (t *trial) stressEcho(name string, sent [16]byte) bool {
	deadline := time.Now().Add(transferTimeout * time.Millisecond)
	t.notes = append(t.notes, fmt.Sprintf("%s sent=%x", name, sent))
	c, err := readStressEcho(sent, t.writerCalls-t.writerFramesBefore, func(data []byte) (int, error) {
		if err := t.ctx.Err(); err != nil {
			return 0, err
		}
		remaining := time.Until(deadline)
		if remaining <= 0 {
			return 0, context.DeadlineExceeded
		}
		return t.d.bulkWithin(0x82, data, int(remaining.Round(time.Millisecond)/time.Millisecond)+1)
	}, func(frame []byte) {
		t.notes = append(t.notes, fmt.Sprintf("%s receive=%x", name, frame))
	})
	if err == context.DeadlineExceeded {
		t.add(name, timeout, "deadline elapsed while waiting for the new echo")
		return false
	}
	if err != nil {
		t.transferError(name+" IN", err, true)
		return false
	}
	t.add(name, c.Result, c.Evidence)
	return c.Result == pass
}

type writerReport struct {
	idle      bool
	calls     int
	bytes     int
	flags     byte
	errorText string
}

func decodeWriterReport(raw []byte, token uint64) (writerReport, bool) {
	if len(raw) != 56 || string(raw[:4]) != "T16W" ||
		binary.LittleEndian.Uint64(raw[4:]) != token || raw[12] > 1 || raw[13] > maxWriterFrames || raw[16]&^3 != 0 {
		return writerReport{}, false
	}
	return writerReport{idle: raw[12] == 1, calls: int(raw[13]),
		bytes: int(binary.LittleEndian.Uint16(raw[14:])), flags: raw[16], errorText: strings.TrimRight(string(raw[24:]), "\x00")}, true
}

func (w writerReport) check(before int) check {
	const name = "core 1 CDC Write"
	evidence := fmt.Sprintf("calls=%d bytes=%d flags=%02x error=%q frames received before reset=%d",
		w.calls, w.bytes, w.flags, w.errorText, before)
	if !w.idle || w.calls < before {
		return check{name, fault, evidence}
	}
	if w.flags != 0 || w.bytes != 16*w.calls {
		return check{name, fail, evidence}
	}
	return check{name, pass, evidence}
}

func (t *trial) awaitWriter() bool {
	deadline := time.Now().Add(500 * time.Millisecond)
	for {
		raw := make([]byte, 56)
		if !t.control("core 1 CDC Write report", 0xc0, 0x5b, 0, 2, raw, true) {
			return false
		}
		w, ok := decodeWriterReport(raw, t.token)
		if !ok {
			t.add("core 1 CDC Write report", fault, fmt.Sprintf("malformed or foreign report %x", raw))
			return false
		}
		if w.idle {
			c := w.check(t.writerFramesBefore)
			t.checks = append(t.checks, c)
			t.notes = append(t.notes, c.Evidence)
			t.writerIdle, t.writerCalls = true, w.calls
			return c.Result == pass
		}
		// The polling window is checked between synchronous USB requests.
		if !time.Now().Before(deadline) {
			t.add("core 1 CDC Write report", timeout, "writer did not stop before the polling deadline")
			return false
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func (t *trial) arm() bool {
	for i := 0; i < 4; i++ {
		if !t.control("arm", 0x40, byte(0x54+i), uint16(t.token>>(16*i)), 2, nil, false) {
			return false
		}
	}
	return true
}

type snapshot struct {
	config, alt, flags, state, layout, enables, pid byte
	words                                           [5]uint32
	worker                                          uint32
	stopCount                                       byte
}

func decode(raw []byte, token uint64, slot byte, layout byte) (snapshot, bool) {
	if len(raw) != 56 || string(raw[:4]) != "T16\x03" || binary.LittleEndian.Uint64(raw[4:]) != token ||
		raw[12] != slot || raw[17] != layout {
		return snapshot{}, false
	}
	s := snapshot{config: raw[13], alt: raw[14], flags: raw[15], state: raw[16],
		layout: raw[17], enables: raw[18], pid: raw[19], worker: binary.LittleEndian.Uint32(raw[48:]), stopCount: raw[23]}
	for i := range s.words {
		s.words[i] = binary.LittleEndian.Uint32(raw[24+4*i:])
	}
	return s, true
}

func (s snapshot) defaultState() bool {
	return s.layout == 1 && s.state == 0 || s.layout == 2 && s.state == 1
}

func (t *trial) snapshot(slot byte, m manifest) (snapshot, bool) {
	raw := make([]byte, 56)
	if !t.control("snapshot", 0xc0, 0x52, uint16(slot), 2, raw, false) {
		return snapshot{}, false
	}
	t.notes = append(t.notes, fmt.Sprintf("snapshot[%d]=%x", slot, raw))
	s, ok := decode(raw, t.token, slot, m.layout())
	ok = ok && (s.flags&32 != 0) == (slot != 0 && t.stress)
	if !ok {
		t.add(fmt.Sprintf("snapshot %d", slot), fault, "missing, foreign or malformed observation")
	}
	return s, ok
}

func resetChecks(before, sample snapshot, coreStress bool) []check {
	if before.defaultState() || before.layout == 2 && before.state != 3 || !sample.defaultState() {
		return []check{{"Default sample", fault, "configured-to-Default hardware phases not established"}}
	}
	checks := []check{classStopCheck(sample)}
	add := func(name string, seeded, cleared bool, evidence string) {
		r := notTested
		if seeded {
			r = pass
			if !cleared {
				r = fail
			}
		}
		checks = append(checks, check{name, r, evidence})
	}
	add("configuration", before.config == 1, sample.config == 0, fmt.Sprintf("%d -> %d", before.config, sample.config))
	add("alternate", before.alt == 1, sample.alt == 0, fmt.Sprintf("%d -> %d", before.alt, sample.alt))
	for i, name := range []string{"class readiness", "logical Halt", "Remote Wakeup enable"} {
		mask := byte(1 << i)
		add(name, before.flags&mask != 0, sample.flags&mask == 0, fmt.Sprintf("flags %02x -> %02x", before.flags, sample.flags))
	}
	if !coreStress {
		if sample.layout == 1 {
			add("RP2 CDC directions disabled", before.enables == 7, sample.enables == 0,
				fmt.Sprintf("%03b -> %03b", before.enables, sample.enables))
		} else {
			// The firmware packs used pipes in the low half and IRQ enables
			// in the high half. The DCP (pipe 0) remains enabled for EP0.
			const dataPipes = 0x03fe
			add("RA4M1 data pipes released", before.words[0]&dataPipes != 0,
				sample.words[0]&(dataPipes|dataPipes<<16) == 0,
				fmt.Sprintf("used+irq mask %08x -> %08x", before.words[0], sample.words[0]))
		}
	}
	return checks
}

func classStopCheck(s snapshot) check {
	const name = "class stop"
	switch s.stopCount {
	case 0:
		return check{name, fail, "no class stop in the qualified Default sample"}
	case 1:
		return check{name, pass, "one class stop before the qualified Default sample"}
	default:
		return check{name, fault, "multiple class stops before the Default sample"}
	}
}

func (t *trial) reconfigured(s snapshot, m manifest, before snapshot, seeded bool) {
	if s.layout == 2 && s.state != 2 && s.state != 3 {
		t.add("configuration restarted", fault, fmt.Sprintf("unexpected RA4M1 DVSQ for class start: %d", s.state))
		return
	}
	t.assert("configuration restarted", !s.defaultState() && s.config == 1 && s.flags&1 != 0,
		fmt.Sprintf("state=%d config=%d flags=%02x", s.state, s.config, s.flags))
	if t.stress {
		return
	}
	if m.layout() == 2 {
		t.assert("RA4M1 CDC pipes restored", s.words[0]&0xffff == before.words[0]&0xffff && s.words[0]&0xffff != 0,
			fmt.Sprintf("used+irq mask %08x", s.words[0]))
		t.notes = append(t.notes, "RA4M1 first DATA0 on wire not measured; requires a bus trace")
		return
	}
	t.assert("RP2 OUT/IN buffer initialization", s.enables == 7 && s.words[0] == 0 && s.words[1] == 0 && s.words[2] == 0x440,
		fmt.Sprintf("enable=%03b words=%08x", s.enables, s.words[:3]))
	if seeded && before.pid&0x30 != 0 {
		t.assert("RP2 software PID initialization", s.pid == 7, fmt.Sprintf("%02x -> %02x", before.pid, s.pid))
	} else {
		t.add("RP2 software PID initialization", notTested, "old bulk PID state did not differ")
	}
	t.notes = append(t.notes, "DATA0 on wire not measured; EP0 STALL bits diagnostic only")
}

func overlapCheck(s snapshot) check {
	if !s.defaultState() || s.flags&32 == 0 || s.stopCount > 1 {
		return check{overlapName, fault, "missing or ambiguous Default-phase evidence"}
	}
	if s.stopCount == 1 && s.flags&16 != 0 {
		return check{overlapName, pass, "the first class stop was observed within the current writer's Write attempt"}
	}
	return check{overlapName, notTested, "no Write attempt bracket covered the observed class stop"}
}

func (t *trial) resetTrial(m manifest, port string) {
	stress := t.stress
	if !t.openLines(false) || !t.echo("baseline CDC echo", false) {
		return
	}
	if err := t.d.alternate(2, 1); err != nil {
		t.transferError("alternate baseline", err, false)
		return
	}
	if !t.control("enable Remote Wakeup", 0, 3, 1, 0, nil, false) ||
		!t.control("seed logical Halt", 2, 3, 0, 0x82, nil, false) || !t.arm() {
		return
	}
	before, haveBefore := t.snapshot(0, m)
	if !haveBefore {
		return
	}
	if stress {
		if !t.control("start core 1 CDC writer", 0x40, 0x5a, 0, 2, nil, false) {
			return
		}
		var first [16]byte
		n, err := t.d.bulk(0x82, first[:])
		if err != nil {
			if isTimeout(err) && t.ctx.Err() == nil {
				t.add("core 1 baseline CDC IN", notTested, fmt.Sprintf("writer transfer not established; partial=%x", first[:n]))
			} else {
				t.transferError("core 1 baseline CDC IN", err, false)
			}
			if t.ctx.Err() == nil {
				t.awaitWriter()
			}
			return
		}
		if !isWriterFrame(first[:n], t.token) {
			t.add("core 1 baseline CDC IN", fault, fmt.Sprintf("%x", first[:n]))
			t.awaitWriter()
			return
		}
		t.writerFramesBefore++
	}
	if !t.alive() {
		return
	}
	t.started = true
	begin := time.Now()
	err := t.d.reset()
	t.notes = append(t.notes, fmt.Sprintf("port reset elapsed=%s result=%v", time.Since(begin), err))
	if !t.alive() {
		return
	}
	if err != nil {
		if !needsReopen(err) {
			t.transferError("port reset", err, true)
			return
		}
		t.d.close()
		t.d = nil
		deadline := time.Now().Add(2 * time.Second)
		for t.alive() {
			t.d, err = openDevice(port)
			if err == nil || time.Now().After(deadline) {
				break
			}
			time.Sleep(50 * time.Millisecond)
		}
		if t.d == nil {
			if t.ctx.Err() == nil {
				t.add("port recovery", fault, fmt.Sprint(err))
			}
			return
		}
	}
	if !t.identify(m) {
		return
	}
	sample, haveSample := t.snapshot(1, m)
	if haveSample {
		t.checks = append(t.checks, resetChecks(before, sample, stress)...)
		t.notes = append(t.notes, fmt.Sprintf("Default sample; lifecycle stop seen=%t; no independent ISR-exit marker", sample.flags&8 != 0))
	}
	if post, ok := t.snapshot(2, m); ok {
		t.reconfigured(post, m, before, haveSample)
	}
	cfg := make([]byte, 1)
	if t.control("restored GET_CONFIGURATION", 0x80, 8, 0, 0, cfg, true) {
		t.assert("restored configuration on EP0", cfg[0] == 1, fmt.Sprintf("%d", cfg[0]))
	}
	if t.descriptors(true) && (!stress || t.awaitWriter()) && t.openLines(true) {
		t.recovered = t.echo("reconfigured CDC echo", true)
	}
	if stress {
		if haveSample {
			t.notes = append(t.notes, fmt.Sprintf("core 1 writes returned at Default=%d, stop callbacks=%d", sample.worker, sample.stopCount))
			t.checks = append(t.checks, overlapCheck(sample))
		} else {
			t.add(overlapName, fault, "Default snapshot unavailable")
		}
	}
}

func (t *trial) execute(m manifest, port string) {
	if !t.alive() {
		return
	}
	var err error
	t.d, err = openDevice(port)
	if err != nil {
		t.transferError("open fixture", err, false)
		return
	}
	defer func() {
		if t.d != nil {
			t.d.close()
		}
	}()
	if !t.identify(m) || !t.descriptors(false) {
		return
	}
	var nonce [8]byte
	if _, err = rand.Read(nonce[:]); err != nil {
		t.add("trial nonce", fault, err.Error())
		return
	}
	t.token = binary.LittleEndian.Uint64(nonce[:])
	t.resetTrial(m, port)
}
