//go:build cgo

package main

import (
	"context"
	"encoding/csv"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strconv"
	"syscall"
	"time"

	"cdctest/t13/internal/protocol"
)

func main() {
	os.Exit(run())
}

func run() (code int) {
	count := flag.Uint64("count", 1, "repetitions of all seven cases; 0 runs until interrupted")
	out := flag.String("out", filepath.Join("t13", "results"), "CSV output directory")
	vid := flag.Uint("vid", protocol.VendorID, "USB vendor ID (e.g. 0xCAFE)")
	pid := flag.Uint("pid", protocol.ProductID, "USB product ID (e.g. 0x5A13)")
	flag.Parse()
	if flag.NArg() != 0 || *out == "" || *count > ^uint64(0)/uint64(len(cases)) ||
		*vid == 0 || *vid > 0xffff || *pid > 0xffff {
		fmt.Fprintln(os.Stderr, "invalid arguments; see -help")
		return 2
	}

	dir, err := filepath.Abs(*out)
	if err == nil {
		err = os.MkdirAll(dir, 0755)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	start := time.Now()
	file, err := os.CreateTemp(dir, "t13-"+start.Format("20060102-150405")+"-*.csv")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	log := csv.NewWriter(file)
	totals := map[string]uint64{}
	var completed uint64
	requested := *count * uint64(len(cases))
	requestedText := strconv.FormatUint(requested, 10)
	if requested == 0 {
		requestedText = "unlimited"
	}

	fmt.Println("==================================================")
	fmt.Println("T13 - Bulk OUT ZLP Receive")
	fmt.Println("Purpose   Check receive callback count, lengths, and order")
	usbID := fmt.Sprintf("%04X:%04X", *vid, *pid)
	fmt.Printf("Host      %s/%s / %s / libusb %s\n", runtime.GOOS, runtime.GOARCH, runtime.Version(), usbVersion())
	fmt.Printf("USB       %s / Bulk OUT 0x%02X / MPS %d B\n", usbID, protocol.BulkOut, protocol.PacketSize)
	fmt.Printf("Timeout   Bulk OUT %d ms / EP0 %d ms\n", bulkTimeoutMS, controlTimeoutMS)
	fmt.Printf("Count     %s trials (7 per sweep)\n", requestedText)

	defer func() {
		log.Flush()
		if err := errors.Join(log.Error(), file.Close()); err != nil {
			fmt.Fprintf(os.Stderr, "CSV error: %v\n", err)
			code = 2
		}
		end := time.Now()
		overall := "FAIL"
		switch {
		case code == 2:
			overall = "ERROR"
		case code == 130 || ctx.Err() != nil:
			overall, code = "ABORTED", 130
		case code == 0:
			overall = "PASS"
		}
		fmt.Printf("==================================================\nRESULT: %s\n", overall)
		printTotals(totals)
		fmt.Printf("Completed    %d/%s\nStart        %s\nEnd          %s\nDuration     %s\nCSV          %s\n",
			completed, requestedText, start.Format(time.RFC3339Nano), end.Format(time.RFC3339Nano), end.Sub(start).Round(time.Millisecond), file.Name())
		failed := totals["FAIL"] + totals["TIMEOUT"] + totals["ERROR"]
		if completed == 0 {
			fmt.Println("Failure rate n/a (0 completed trials)")
		} else {
			fmt.Printf("Failure rate %.2f%% (%d FAIL+TIMEOUT+ERROR / %d completed trials)\n",
				100*float64(failed)/float64(completed), failed, completed)
		}
	}()

	writeRow := func(row []string) bool {
		log.Write(row)
		log.Flush()
		return log.Error() == nil
	}
	if !writeRow([]string{"test", "run_start", "trial", "trial_id", "case", "start", "end", "elapsed_ms", "outcome",
		"usb_path", "expected", "written", "callback_count", "received", "error", "usb_id"}) {
		return 2
	}
	d, err := openDevice(uint16(*vid), uint16(*pid))
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		if ctx.Err() != nil {
			return 130
		}
		return 2
	}
	defer d.close()
	fmt.Printf("Device    %s\n", d.path)
	fmt.Println("--------------------------------------------------")

	for index := uint64(0); requested == 0 || index < requested; index++ {
		if ctx.Err() != nil {
			return 130
		}
		caseIndex := index % uint64(len(cases))
		want := cases[caseIndex]
		id := uint16(index%65535 + 1)
		begin := time.Now()
		r := runTrial(ctx, d, id, want)
		end := time.Now()
		elapsed := end.Sub(begin)
		totals[r.outcome]++
		if r.outcome != "ABORTED" {
			completed++
		}
		countText, received, detail := "", "", ""
		if r.report != nil {
			countText, received = fmt.Sprint(r.report.Count()), fmt.Sprint(r.report.Lengths())
		}
		if r.err != nil {
			detail = r.err.Error()
		}
		fmt.Printf("[%d/%s] %-7s %s  case %d %v\n", index+1, requestedText, r.outcome,
			elapsed.Round(time.Millisecond), caseIndex+1, want)
		if r.outcome != "PASS" {
			fmt.Printf("       Writes %v\n", r.written)
			if r.report != nil {
				fmt.Printf("       Callbacks %s / lengths %s\n", countText, received)
			}
			fmt.Printf("       %s\n", detail)
		}
		if !writeRow([]string{"T13", start.Format(time.RFC3339Nano), fmt.Sprint(index + 1), fmt.Sprint(id), fmt.Sprint(caseIndex + 1),
			begin.Format(time.RFC3339Nano), end.Format(time.RFC3339Nano), fmt.Sprint(elapsed.Milliseconds()), r.outcome,
			d.path, fmt.Sprint(want), fmt.Sprint(r.written), countText, received, detail, usbID}) {
			return 2
		}
		if (index+1)%uint64(len(cases)) == 0 && (requested == 0 || index+1 < requested) {
			fmt.Printf("Completed %d/%s  ", completed, requestedText)
			printTotals(totals)
		}
		if r.stop {
			switch r.outcome {
			case "ABORTED":
				return 130
			case "ERROR":
				return 2
			default:
				return 1
			}
		}
	}

	if totals["PASS"] != requested {
		return 1
	}
	return 0
}

func printTotals(totals map[string]uint64) {
	fmt.Printf("PASS=%d  FAIL=%d  TIMEOUT=%d  ERROR=%d  ABORTED=%d\n",
		totals["PASS"], totals["FAIL"], totals["TIMEOUT"], totals["ERROR"], totals["ABORTED"])
}
