package main

import (
	"context"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const testID = "T16"

type manifest struct {
	Test             string
	BuildID          string
	Target           string
	Scheduler        string
	TinyGoCommit     string
	TinyGoDiffSHA256 string
	Compiler         string
	CompilerSHA256   string
	FixtureSHA256    string
	FirmwareSHA256   string
}

func (m manifest) layout() byte {
	if m.Target == "arduino-uno-r4-wifi" {
		return 2
	}
	return 1
}

func (m manifest) valid() bool {
	if m.Test != testID || !validHex(m.BuildID, 28) || !validHex(m.TinyGoCommit, 20) || m.Compiler == "" ||
		!validHex(m.TinyGoDiffSHA256, 32) || !validHex(m.CompilerSHA256, 32) ||
		!validHex(m.FixtureSHA256, 32) || !validHex(m.FirmwareSHA256, 32) {
		return false
	}
	return m.rp2() && (m.Scheduler == "tasks" || m.Scheduler == "cores") ||
		m.layout() == 2 && m.Scheduler == "tasks"
}

func (m manifest) rp2() bool {
	return m.Target == "pico" || m.Target == "pico2"
}

func (m manifest) supportsCDCReset() bool {
	return m.rp2() && m.Scheduler == "cores"
}

func validHex(s string, size int) bool {
	raw, err := hex.DecodeString(s)
	return err == nil && len(raw) == size
}

func readJSON(path string, dst any) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(raw, dst)
}

func save(w *csv.Writer, row []string) error {
	if err := w.Write(row); err != nil {
		return err
	}
	w.Flush()
	return w.Error()
}

func run() (exit int) {
	port := flag.String("port", "", "Linux physical USB port, e.g. 1-1.2")
	manifestPath := flag.String("manifest", "", "firmware build JSON manifest")
	stress := flag.Bool("cdc-tx-reset", false, "reset during core 1 CDC writing (Pico/Pico 2 cores only)")
	count := flag.Int("count", 1, "iterations (0 = unlimited)")
	out := flag.String("out", "t16/results", "CSV directory")
	flag.Parse()
	var m manifest
	if readJSON(*manifestPath, &m) != nil || !m.valid() || *count < 0 || *port == "" {
		fmt.Fprintln(os.Stderr, "invalid or missing test manifest or port")
		flag.Usage()
		return 2
	}
	mode := "normal"
	if *stress {
		if !m.supportsCDCReset() {
			fmt.Fprintln(os.Stderr, "-cdc-tx-reset requires a Pico or Pico 2 cores build")
			return 2
		}
		mode = "cdc-tx-reset"
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	start := time.Now()
	if err := os.MkdirAll(*out, 0755); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	path := filepath.Join(*out, "t16-v3-"+mode+"-"+start.Format("20060102T150405.000000000-0700")+".csv")
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	defer func() {
		if err := f.Close(); err != nil {
			fmt.Fprintln(os.Stderr, err)
			exit = 2
		}
	}()
	w := csv.NewWriter(f)
	if err := save(w, []string{"test", "mode", "record", "iteration", "port", "start", "end", "elapsed_ns", "result", "token", "stimulated", "manifest", "checks", "observations"}); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	meta, _ := json.Marshal(m)
	host, _ := os.Hostname()
	requested := strconv.Itoa(*count)
	if *count == 0 {
		requested = "∞"
	}
	fmt.Printf("%s / %s / %s / scheduler=%s / build=%s\nHost %s %s/%s / port %s / %s trials\n",
		testID, mode, m.Target, m.Scheduler, m.BuildID, host, runtime.GOOS, runtime.GOARCH, *port, requested)
	totals := make(map[result]int)
	completed, stimulated := 0, 0
	for i := 1; ctx.Err() == nil && (*count == 0 || i <= *count); i++ {
		begin := time.Now()
		t := trial{ctx: ctx, stress: *stress}
		t.execute(m, *port)
		end := time.Now()
		r := verdict(t.checks)
		totals[r]++
		if t.started {
			stimulated++
		}
		if r != aborted {
			completed++
		}
		fmt.Printf("[%d/%s] %s %s\n", i, requested, r, end.Sub(begin).Round(time.Millisecond))
		for _, c := range t.checks {
			if c.Result != pass {
				fmt.Printf("    %s %s — %s\n", c.Result, c.Name, c.Evidence)
			}
		}
		details, _ := json.Marshal(t.checks)
		if err := save(w, []string{testID, mode, "trial", strconv.Itoa(i), *port, begin.Format(time.RFC3339Nano),
			end.Format(time.RFC3339Nano), strconv.FormatInt(end.Sub(begin).Nanoseconds(), 10),
			string(r), fmt.Sprintf("%016x", t.token), strconv.FormatBool(t.started), string(meta), string(details), strings.Join(t.notes, "\n")}); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 2
		}
		if !t.canRepeat(r) {
			break
		}
	}
	end := time.Now()
	var outcomes []check
	for r := range totals {
		outcomes = append(outcomes, check{Result: r})
	}
	if errors.Is(ctx.Err(), context.Canceled) && (*count == 0 || completed < *count) {
		outcomes = append(outcomes, check{Result: aborted})
	}
	r := verdict(outcomes)
	summary := fmt.Sprintf("PASS=%d FAIL=%d TIMEOUT=%d ERROR=%d ABORTED=%d NOT_TESTED=%d; stimulated=%d",
		totals[pass], totals[fail], totals[timeout], totals[fault], totals[aborted], totals[notTested], stimulated)
	rate := "n/a"
	if n := totals[pass] + totals[fail]; n != 0 {
		rate = fmt.Sprintf("%.2f%% (%d/%d)", 100*float64(totals[fail])/float64(n), totals[fail], n)
	}
	if err := save(w, []string{testID, mode, "run", strconv.Itoa(completed), *port, start.Format(time.RFC3339Nano),
		end.Format(time.RFC3339Nano), strconv.FormatInt(end.Sub(start).Nanoseconds(), 10),
		string(r), "", strconv.Itoa(stimulated), string(meta), "", summary + "; FAIL/(PASS+FAIL)=" + rate}); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	fmt.Printf("RESULT %s\n%s\nCompleted %d/%s / elapsed %s / FAIL/(PASS+FAIL) %s\nStart %s / end %s\nCSV %s\n",
		r, summary, completed, requested, end.Sub(start), rate, start.Format(time.RFC3339Nano), end.Format(time.RFC3339Nano), path)
	if r != pass {
		return 1
	}
	return 0
}

func main() { os.Exit(run()) }
