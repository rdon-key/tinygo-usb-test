package main

import (
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"time"
)

const anchorSize = 8

type change struct {
	sent, received, sentLen, receivedLen int
	ambiguous                            bool
}
type analysis struct {
	prefix, suffix, first int
	changes               []change
}

func analyzeCaptured(sent, received []byte, overflow int) analysis {
	// A smaller board may retain only the prefix of the received stream.
	// The reported overflow is a capture limit, not evidence of data loss.
	if overflow > 0 && len(sent) > len(received) {
		sent = sent[:len(received)]
	}
	return analyze(sent, received)
}

// Anchors are accepted only when the eight-byte sequence is unique in both
// remaining inputs. Unmatched regions are hypotheses, not proven edits.
func analyze(sent, received []byte) analysis {
	a := analysis{first: -1}
	for a.prefix < len(sent) && a.prefix < len(received) && sent[a.prefix] == received[a.prefix] {
		a.prefix++
	}
	for a.suffix < len(sent)-a.prefix && a.suffix < len(received)-a.prefix && sent[len(sent)-1-a.suffix] == received[len(received)-1-a.suffix] {
		a.suffix++
	}
	if a.prefix == len(sent) && a.prefix == len(received) {
		return a
	}
	a.first = a.prefix
	se, re := len(sent)-a.suffix, len(received)-a.suffix
	// Index only the unmatched region. Repeated anchors are excluded.
	type entry struct{ pos, count int }
	index := make(map[string]entry)
	for j := a.prefix; j+anchorSize <= re; j++ {
		k := string(received[j : j+anchorSize])
		e := index[k]
		e.pos = j
		e.count++
		index[k] = e
	}
	counts := make(map[string]int)
	for i := a.prefix; i+anchorSize <= se; i++ {
		counts[string(sent[i:i+anchorSize])]++
	}
	i, j := a.prefix, a.prefix
	for i < se && j < re {
		if sent[i] == received[j] {
			i++
			j++
			continue
		}
		si, rj := -1, -1
		// Pick the closest unique anchor by total displacement, not a single byte.
		best := int(^uint(0) >> 1)
		for x := i; x+anchorSize <= se && x-i <= 4096; x++ {
			e, ok := index[string(sent[x:x+anchorSize])]
			if ok && e.count == 1 && counts[string(sent[x:x+anchorSize])] == 1 && e.pos >= j {
				d := x - i + e.pos - j
				if d < best {
					best = d
					si = x
					rj = e.pos
				}
				if x-i > best {
					break
				}
			}
		}
		if si < 0 {
			break
		}
		a.changes = append(a.changes, change{i, j, si - i, rj - j, true})
		i, j = si, rj
	}
	if i < se || j < re {
		a.changes = append(a.changes, change{i, j, se - i, re - j, true})
	}
	return a
}

func getDetail(p io.ReadWriter, sent []byte, total int) error {
	deadline := time.Now().Add(20 * time.Second)
	if _, err := writeAll(p, []byte("S2 DATA\n"), deadline); err != nil {
		return err
	}
	line, err := readLine(p, deadline)
	if err != nil {
		return err
	}
	f := strings.Fields(line)
	if len(f) != 4 || f[0] != "S2" || f[1] != "DATA" {
		return fmt.Errorf("invalid data header %q", line)
	}
	n, e := strconv.Atoi(f[2])
	overflow, e2 := strconv.Atoi(f[3])
	if e != nil || e2 != nil || n < 0 || n > 65536 || overflow < 0 || n+overflow != total {
		return fmt.Errorf("invalid data lengths %q", line)
	}
	received := make([]byte, n)
	for pos := 0; pos < n; {
		if !time.Now().Before(deadline) {
			return fmt.Errorf("TIMEOUT reading data")
		}
		nr, er := p.Read(received[pos:])
		if nr < 0 || nr > n-pos {
			return fmt.Errorf("invalid read count")
		}
		pos += nr
		if er != nil {
			return er
		}
		if nr == 0 {
			time.Sleep(time.Millisecond)
		}
	}
	if err = os.WriteFile("s2-sent.bin", sent, 0644); err != nil {
		return err
	}
	if err = os.WriteFile("s2-received.bin", received, 0644); err != nil {
		return err
	}
	fmt.Printf("Capture    : %d bytes, overflow %d bytes\nFiles      : s2-sent.bin, s2-received.bin\n", n, overflow)
	a := analyzeCaptured(sent, received, overflow)
	fmt.Printf("Prefix     : %d\nSuffix     : %d\nFirst difference: %d (-1 means none)\n", a.prefix, a.suffix, a.first)
	for _, c := range a.changes {
		kind := "replacement or mixed edits"
		if c.sentLen > 0 && c.receivedLen == 0 {
			kind = "missing sent data"
		}
		if c.sentLen == 0 && c.receivedLen > 0 {
			kind = "insertion or duplication"
		}
		fmt.Printf("Possible %s (uncertain): sent offset %d length %d; received offset %d length %d; offset %d -> %d\n", kind, c.sent, c.sentLen, c.received, c.receivedLen, c.received-c.sent, c.received+c.receivedLen-c.sent-c.sentLen)
	}
	if overflow > 0 {
		fmt.Println("Capture incomplete: analysis covers only the saved prefix.")
	}
	return nil
}
