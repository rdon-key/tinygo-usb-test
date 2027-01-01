package main

import (
	"encoding/binary"
	"fmt"
	"regexp"
	"syscall"
	"unsafe"
)

// serialPort uses overlapped I/O. Windows runs the operations on a synchronous
// handle one after another, so a blocked write would also block the reads.
type serialPort struct {
	h           syscall.Handle
	read, write operation
}

// operation owns its memory, because Windows uses it until the I/O ends.
type operation struct {
	ov  syscall.Overlapped
	n   uint32
	buf [4096]byte
}

const fileFlagOverlapped = 0x40000000

func validPort(port string) bool {
	return regexp.MustCompile(`^COM[1-9][0-9]*$`).MatchString(port)
}

var kernel = syscall.NewLazyDLL("kernel32.dll")

// finish waits for a started operation. The COM timeouts bound the wait.
func (p *serialPort) finish(op *operation, err error) (int, error) {
	if err != nil && err != syscall.ERROR_IO_PENDING {
		return 0, err
	}
	r, _, e := kernel.NewProc("GetOverlappedResult").Call(uintptr(p.h),
		uintptr(unsafe.Pointer(&op.ov)), uintptr(unsafe.Pointer(&op.n)), 1)
	if r == 0 {
		return 0, fmt.Errorf("GetOverlappedResult: %w", e)
	}
	return int(op.n), nil
}

func (p *serialPort) Read(b []byte) (int, error) {
	op := &p.read
	size := min(len(b), len(op.buf))
	n, err := p.finish(op, syscall.ReadFile(p.h, op.buf[:size], &op.n, &op.ov))
	return copy(b, op.buf[:n]), err
}

func (p *serialPort) Write(b []byte) (int, error) {
	op := &p.write
	size := copy(op.buf[:], b)
	return p.finish(op, syscall.WriteFile(p.h, op.buf[:size], &op.n, &op.ov))
}

func comm(name string, h syscall.Handle, p unsafe.Pointer) error {
	r, _, e := kernel.NewProc(name).Call(uintptr(h), uintptr(p))
	if r == 0 {
		return fmt.Errorf("%s: %w", name, e)
	}
	return nil
}

func openPort(port string) (*serialPort, error) {
	name, e := syscall.UTF16PtrFromString(`\\.\` + port)
	if e != nil {
		return nil, e
	}
	h, e := syscall.CreateFile(name, syscall.GENERIC_READ|syscall.GENERIC_WRITE, 0, nil, syscall.OPEN_EXISTING, fileFlagOverlapped, 0)
	if e != nil {
		return nil, e
	}
	p := &serialPort{h: h}
	// Win32 DCB (28 bytes): binary, DTR enabled, RTS enabled, no flow control,
	// 115200 baud, 8 data bits, no parity, one stop bit.
	var dcb [28]byte
	binary.LittleEndian.PutUint32(dcb[:], 28)
	if e = comm("GetCommState", h, unsafe.Pointer(&dcb[0])); e == nil {
		binary.LittleEndian.PutUint32(dcb[4:], 115200)
		binary.LittleEndian.PutUint32(dcb[8:], 0x1011)
		dcb[18] = 8
		dcb[19] = 0
		dcb[20] = 0
		e = comm("SetCommState", h, unsafe.Pointer(&dcb[0]))
	}
	// A read returns the available bytes, or waits up to 50ms for the first
	// one. A write waits up to 7000ms.
	timeouts := [5]uint32{0xffffffff, 0xffffffff, 50, 0, 7000}
	if e == nil {
		e = comm("SetCommTimeouts", h, unsafe.Pointer(&timeouts[0]))
	}
	for _, op := range []*operation{&p.read, &p.write} {
		if e != nil {
			break
		}
		// Manual reset, because GetOverlappedResult waits for the event.
		event, _, err := kernel.NewProc("CreateEventW").Call(0, 1, 0, 0)
		if event == 0 {
			e = fmt.Errorf("CreateEventW: %w", err)
		}
		op.ov.HEvent = syscall.Handle(event)
	}
	if e != nil {
		syscall.CloseHandle(h)
		return nil, e
	}
	return p, nil
}
