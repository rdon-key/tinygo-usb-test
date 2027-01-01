package main

/*
#cgo pkg-config: libusb-1.0
#include <libusb.h>
*/
import "C"

import (
	"crypto/rand"
	"encoding/binary"
	"encoding/csv"
	"flag"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
	"unsafe"
)

const (
	vid       = 0x2e8a
	pid       = 0x000a
	full      = 0x8000
	available = 0x0400
)

type device struct {
	ctx      *C.libusb_context
	handle   *C.libusb_device_handle
	claimed  []int
	detached []int
}

func usbError(op string, rc C.int) error {
	return fmt.Errorf("%s: %s (%d)", op, C.GoString(C.libusb_error_name(rc)), int(rc))
}

func openDevice(port string) (*device, error) {
	d := &device{}
	if rc := C.libusb_init(&d.ctx); rc < 0 {
		return nil, usbError("libusb_init", rc)
	}
	ok := false
	defer func() {
		if !ok {
			d.close(true)
		}
	}()
	var list **C.libusb_device
	n := C.libusb_get_device_list(d.ctx, &list)
	if n < 0 {
		return nil, usbError("libusb_get_device_list", C.int(n))
	}
	defer C.libusb_free_device_list(list, 1)
	for _, candidate := range unsafe.Slice(list, int(n)) {
		var ports [7]C.uint8_t
		count := C.libusb_get_port_numbers(candidate, &ports[0], C.int(len(ports)))
		if count <= 0 {
			continue
		}
		parts := make([]string, int(count))
		for i := range parts {
			parts[i] = strconv.Itoa(int(ports[i]))
		}
		if fmt.Sprintf("%d-%s", int(C.libusb_get_bus_number(candidate)), strings.Join(parts, ".")) != port {
			continue
		}
		var desc C.struct_libusb_device_descriptor
		if rc := C.libusb_get_device_descriptor(candidate, &desc); rc < 0 {
			return nil, usbError("descriptor", rc)
		}
		if desc.idVendor != vid || desc.idProduct != pid {
			return nil, fmt.Errorf("%s: unexpected USB ID %04x:%04x", port, uint16(desc.idVendor), uint16(desc.idProduct))
		}
		if rc := C.libusb_open(candidate, &d.handle); rc < 0 {
			return nil, usbError("libusb_open", rc)
		}
		for _, iface := range []int{2, 3} {
			if C.libusb_kernel_driver_active(d.handle, C.int(iface)) == 1 {
				if rc := C.libusb_detach_kernel_driver(d.handle, C.int(iface)); rc < 0 {
					return nil, usbError("detach MIDI driver", rc)
				}
				d.detached = append(d.detached, iface)
			}
			if rc := C.libusb_claim_interface(d.handle, C.int(iface)); rc < 0 {
				return nil, usbError("claim MIDI interface", rc)
			}
			d.claimed = append(d.claimed, iface)
		}
		ok = true
		return d, nil
	}
	return nil, fmt.Errorf("no Pico at USB port %s", port)
}

func (d *device) close(restore bool) {
	if d.handle != nil {
		for i := len(d.claimed) - 1; i >= 0; i-- {
			C.libusb_release_interface(d.handle, C.int(d.claimed[i]))
		}
		if restore {
			for i := len(d.detached) - 1; i >= 0; i-- {
				C.libusb_attach_kernel_driver(d.handle, C.int(d.detached[i]))
			}
		}
		C.libusb_close(d.handle)
	}
	if d.ctx != nil {
		C.libusb_exit(d.ctx)
	}
}

func (d *device) control(op string, kind, request byte, token uint16, data []byte) error {
	var p *C.uchar
	if len(data) != 0 {
		p = (*C.uchar)(unsafe.Pointer(&data[0]))
	}
	rc := C.libusb_control_transfer(d.handle, C.uint8_t(kind), C.uint8_t(request),
		C.uint16_t(token), 2, p, C.uint16_t(len(data)), 1500)
	if rc < 0 {
		return usbError(op, rc)
	}
	if int(rc) != len(data) {
		return fmt.Errorf("%s: length %d, expected %d", op, int(rc), len(data))
	}
	return nil
}

type status struct {
	token                      uint16
	armed                      bool
	writeBytes                 byte
	completions, stops, starts uint16
	buffer, stopBuffer         uint32
	stopCompletions            uint16
	enabled                    bool
}

func (d *device) status() (status, error) {
	var b [32]byte
	if err := d.control("status", 0xc1, 0x61, 0, b[:]); err != nil {
		return status{}, err
	}
	if string(b[:4]) != "T21\x01" {
		return status{}, fmt.Errorf("invalid status magic")
	}
	return status{
		token: binary.LittleEndian.Uint16(b[4:]), armed: b[6] == 1,
		writeBytes: b[7], completions: binary.LittleEndian.Uint16(b[8:]),
		stops: binary.LittleEndian.Uint16(b[10:]), starts: binary.LittleEndian.Uint16(b[12:]),
		buffer: binary.LittleEndian.Uint32(b[14:]), stopBuffer: binary.LittleEndian.Uint32(b[18:]),
		stopCompletions: binary.LittleEndian.Uint16(b[22:]), enabled: b[24] == 1,
	}, nil
}

func (d *device) buildID() (string, error) {
	var b [64]byte
	if err := d.control("build ID", 0xc1, 0x63, 0, b[:]); err != nil {
		return "", err
	}
	return strings.TrimRight(string(b[:]), "\x00"), nil
}

func (d *device) readMIDI() ([]byte, error) {
	var b [64]byte
	var n C.int
	rc := C.libusb_bulk_transfer(d.handle, 0x83, (*C.uchar)(unsafe.Pointer(&b[0])), 64, &n, 500)
	if rc == C.LIBUSB_ERROR_TIMEOUT && n == 0 {
		return nil, nil
	}
	if rc < 0 {
		return nil, usbError("bulk IN", rc)
	}
	return append([]byte(nil), b[:n]...), nil
}

type result struct {
	start, end, outcome, detail string
	port, buildID               string
	token                       uint16
	before, after, post         status
	packet                      []byte
}

func run(port, expectedID string, r *result) error {
	d, err := openDevice(port)
	if err != nil {
		return err
	}
	defer func() {
		if d != nil {
			d.close(true)
		}
	}()
	if id, err := d.buildID(); err != nil {
		return err
	} else if id != expectedID {
		return fmt.Errorf("build ID %q, expected %q", id, expectedID)
	}
	var nonce [2]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		return err
	}
	r.token = binary.LittleEndian.Uint16(nonce[:])
	r.before, err = d.status()
	if err != nil {
		return err
	}
	if err = d.control("arm", 0x41, 0x60, r.token, nil); err != nil {
		return err
	}
	r.before, err = d.status()
	if err != nil {
		return err
	}
	fmt.Printf("before: %+v\n", r.before)
	if !r.before.armed || r.before.token != r.token || r.before.writeBytes != 8 ||
		r.before.completions != 0 || !r.before.enabled || r.before.buffer&(full|available) != full|available {
		r.outcome, r.detail = "NOT_TESTED", "pending MIDI IN packet was not established before reset"
		return nil
	}
	if rc := C.libusb_reset_device(d.handle); rc < 0 {
		return usbError("libusb_reset_device", rc)
	}
	d.close(false)
	d = nil
	deadline := time.Now().Add(5 * time.Second)
	for {
		d, err = openDevice(port)
		if err == nil {
			break
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("re-enumeration: %w", err)
		}
		time.Sleep(100 * time.Millisecond)
	}
	if id, err := d.buildID(); err != nil {
		return err
	} else if id != expectedID {
		return fmt.Errorf("post-reset build ID %q", id)
	}
	r.after, err = d.status()
	if err != nil {
		return err
	}
	fmt.Printf("after reset: %+v\n", r.after)
	if !r.after.armed || r.after.token != r.token || r.after.stops <= r.before.stops ||
		r.after.starts <= r.before.starts || r.after.completions != r.before.completions ||
		r.after.stopCompletions != r.before.completions || r.after.stopBuffer&(full|available) != full|available ||
		r.after.buffer&(full|available) != 0 || !r.after.enabled {
		r.outcome, r.detail = "NOT_TESTED", "reset, class stop, or abandoned transfer could not be confirmed"
		return nil
	}
	if err = d.control("post-reset write", 0x41, 0x62, r.token, nil); err != nil {
		return err
	}
	r.post, err = d.status()
	if err != nil {
		return err
	}
	r.packet, err = d.readMIDI()
	if err != nil {
		return err
	}
	fmt.Printf("after write: %+v packet=%x\n", r.post, r.packet)
	if r.post.writeBytes != 4 {
		r.outcome, r.detail = "ERROR", "post-reset Write did not accept four bytes"
		return nil
	}
	if len(r.packet) == 0 && r.post.buffer&(full|available) == 0 {
		r.outcome, r.detail = "REPRODUCED", "old waitTxc prevented a new IN transfer after the old transfer was abandoned"
	} else if string(r.packet) == string([]byte{0x09, 0x90, 0x3d, 0x40}) {
		r.outcome, r.detail = "NOT_REPRODUCED", "new MIDI packet was delivered after reset"
	} else {
		r.outcome, r.detail = "FAIL", "unexpected old or malformed MIDI packet, or inconsistent buffer state"
	}
	return nil
}

func save(path string, r result) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
	if err != nil {
		return err
	}
	defer f.Close()
	w := csv.NewWriter(f)
	w.Write([]string{"start", "end", "port", "build_id", "token", "outcome", "detail", "pre_completions", "pre_stops", "pre_buffer", "post_reset_completions", "post_reset_stops", "stop_buffer", "post_write_buffer", "received_packet"})
	w.Write([]string{r.start, r.end, r.port, r.buildID, strconv.Itoa(int(r.token)), r.outcome, r.detail,
		strconv.Itoa(int(r.before.completions)), strconv.Itoa(int(r.before.stops)), fmt.Sprintf("%08x", r.before.buffer),
		strconv.Itoa(int(r.after.completions)), strconv.Itoa(int(r.after.stops)), fmt.Sprintf("%08x", r.after.stopBuffer),
		fmt.Sprintf("%08x", r.post.buffer), fmt.Sprintf("%x", r.packet)})
	w.Flush()
	return w.Error()
}

func main() {
	port := flag.String("port", "", "physical USB port, such as 1-1.2")
	id := flag.String("build-id", "", "expected firmware BuildID")
	out := flag.String("out", "", "new CSV output path")
	flag.Parse()
	if *port == "" || *id == "" || *out == "" {
		flag.Usage()
		os.Exit(2)
	}
	r := result{start: time.Now().Format(time.RFC3339Nano), port: *port, buildID: *id}
	if err := run(*port, *id, &r); err != nil {
		r.outcome, r.detail = "ERROR", err.Error()
	}
	r.end = time.Now().Format(time.RFC3339Nano)
	if err := save(*out, r); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	fmt.Printf("%s: %s\nCSV: %s\n", r.outcome, r.detail, *out)
	if r.outcome == "ERROR" || r.outcome == "NOT_TESTED" || r.outcome == "FAIL" {
		os.Exit(1)
	}
}
