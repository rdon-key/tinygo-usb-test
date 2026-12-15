package main

import (
	"context"
	"fmt"
	"reflect"
	"testing"

	"cdctest/t13/internal/protocol"
)

type recordedDevice struct {
	calls    []byte
	reported []byte
}

func (d *recordedDevice) write(size int) (uint32, error) {
	d.calls = append(d.calls, byte(size))
	return uint32(size), nil
}

func (d *recordedDevice) control(request byte, id uint16) (protocol.Report, uint32, error) {
	d.calls = append(d.calls, request)
	report := protocol.NewReport(id)
	if request == protocol.Snapshot {
		for _, length := range d.reported {
			report.Record(int(length))
		}
	}
	return report, protocol.ReportSize, nil
}

func TestCallbackVerdict(t *testing.T) {
	check := func(t *testing.T, sent, reported []byte, outcome string) {
		t.Helper()
		d := &recordedDevice{reported: reported}
		result := runTrial(context.Background(), d, 0x1234, sent)
		if result.outcome != outcome || result.stop {
			t.Fatalf("reported %v after writing %v: got %s (stop=%t, error=%v), want %s",
				reported, sent, result.outcome, result.stop, result.err, outcome)
		}
		expectedCalls := append([]byte{protocol.Arm}, sent...)
		expectedCalls = append(expectedCalls, protocol.Snapshot, protocol.Snapshot)
		if !reflect.DeepEqual(d.calls, expectedCalls) {
			t.Fatalf("calls = %v, want %v", d.calls, expectedCalls)
		}
	}
	for _, sent := range cases {
		t.Run(fmt.Sprint(sent), func(t *testing.T) {
			check(t, sent, sent, "PASS")
		})
	}
	t.Run("dropped ZLP", func(t *testing.T) {
		check(t, []byte{0}, nil, "FAIL")
	})
	t.Run("duplicate or automatic ZLP", func(t *testing.T) {
		check(t, []byte{64}, []byte{64, 0}, "FAIL")
	})
	t.Run("reordered packets", func(t *testing.T) {
		check(t, []byte{0, 1}, []byte{1, 0}, "FAIL")
	})
}
