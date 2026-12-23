#!/usr/bin/env python3
import argparse
from collections import Counter
import csv
from dataclasses import dataclass
from datetime import datetime
from pathlib import Path
import platform
import signal
import struct
import time

import usb.backend.libusb1
import usb.core
import usb.util

VID, PID = 0xCAFE, 0x5A15
PRODUCT = "T15 CDC Recovery"
TIMEOUT_MS = 1500
STEPS = tuple(f"F{i}" for i in range(1, 11))


class Failure(Exception):
    pass


def require(ok, detail):
    if not ok:
        raise Failure(detail)
    return detail


def timestamp():
    return datetime.now().astimezone().isoformat(timespec="milliseconds")


@dataclass(frozen=True)
class State:
    injections: int
    config: int
    alternate: int
    halted: int
    ready: int
    armed: int
    stop_result: int
    was_stopped: int


def physical_port(dev):
    return dev.bus, tuple(dev.port_numbers or ())


class Board:
    def __init__(self, backend, port):
        self.backend = backend
        self.port = port
        self.dev = None
        self.drivers = ()

    def connect(self, wait=0):
        deadline = time.monotonic() + wait
        while True:
            candidates = list(usb.core.find(find_all=True, backend=self.backend,
                                            idVendor=VID, idProduct=PID))
            if self.port is not None:
                candidates = [d for d in candidates if physical_port(d) == self.port]
            require(len(candidates) <= 1, "multiple T15 boards; use --bus and --ports")
            if candidates:
                self.dev = candidates[0]
                self.port = physical_port(self.dev)
                require(self.port[0] and self.port[1], "USB bus and physical port unavailable")
                actual = usb.util.get_string(self.dev, self.dev.iProduct, langid=0x0409)
                require(actual == PRODUCT, f"unexpected product {actual!r}")
                return
            if not wait:
                raise Failure(f"no T15 board {VID:04x}:{PID:04x}")
            if time.monotonic() >= deadline:
                raise TimeoutError(f"board not found after reset at {self.port}")
            time.sleep(0.1)

    def claim_cdc(self):
        for interface in (0, 1):
            if self.dev.is_kernel_driver_active(interface):
                self.dev.detach_kernel_driver(interface)
            usb.util.claim_interface(self.dev, interface)

    def close(self):
        if self.dev is None:
            return
        dev, self.dev = self.dev, None
        usb.util.dispose_resources(dev)
        try:
            for interface in self.drivers:
                if not dev.is_kernel_driver_active(interface):
                    dev.attach_kernel_driver(interface)
        finally:
            usb.util.dispose_resources(dev)

    def control(self, request_type, request, value=0, index=0, length=None):
        payload = None if length is None else length
        result = self.dev.ctrl_transfer(request_type, request, value, index, payload,
                                        timeout=TIMEOUT_MS)
        if length is None:
            require(result == 0, f"control {request:#04x}: wrote {result} bytes")
            return None
        return bytes(result)

    def state(self):
        data = self.control(0xC0, 0x52, index=2, length=16)
        require(len(data) == 16 and data[:4] == b"T15\x01",
                f"invalid T15 state response {data.hex()}")
        return State(*struct.unpack_from("<I7B", data, 4))

    def configuration(self):
        data = self.control(0x80, 8, length=1)
        require(len(data) == 1, f"GET_CONFIGURATION returned {data.hex()!r}")
        return data[0]

    def arm_and_stall(self, previous):
        self.control(0x40, 0x51, index=2)
        armed = self.state()
        require((armed.config, armed.alternate, armed.halted, armed.ready, armed.armed)
                == (1, 7, 1, 1, 1) and armed.injections == previous,
                f"arming did not seed state: {armed}")
        try:
            self.control(0x00, 9, value=1)
        except usb.core.USBError as error:
            if error.backend_error_code != -9:
                raise
        else:
            raise Failure("SET_CONFIGURATION succeeded with injection armed")
        state = self.state()
        require(state.injections == (previous + 1) % (1 << 32) and
                (state.ready, state.armed, state.stop_result, state.was_stopped)
                == (0, 0, 1, 1), f"unexpected injection evidence: {state}")
        return state

    def echo(self, iteration, phase):
        self.control(0x21, 0x22, value=3, index=0)
        for sequence in range(2):
            payload = struct.pack("<4sQBBH", b"T15!", iteration, phase, sequence, 0xA55A)
            written = self.dev.write(0x02, payload, timeout=TIMEOUT_MS)
            require(written == len(payload), f"CDC OUT wrote {written} bytes")
            reply = bytes(self.dev.read(0x82, 64, timeout=TIMEOUT_MS))
            require(reply == payload, f"CDC sent {payload.hex()}, received {reply.hex()}")
        return "two exact 16-byte CDC echoes"

    def device_descriptor(self):
        data = self.control(0x80, 6, value=0x0100, length=18)
        require(len(data) == 18 and data[:2] == b"\x12\x01" and data[-1] == 1
                and struct.unpack_from("<HH", data, 8) == (VID, PID),
                f"unexpected GET_DESCRIPTOR response {data.hex()}")
        return f"GET_DESCRIPTOR {data.hex()}"

    def retry(self, injections):
        self.control(0x00, 9, value=1)
        config, state = self.configuration(), self.state()
        require(config == 1 and (state.config, state.ready, state.armed, state.injections)
                == (1, 1, 0, injections), f"retry config={config}, {state}")
        return f"SET_CONFIGURATION ACK, GET_CONFIGURATION={config}, {state}"

    def reset(self, injections):
        old_address = self.dev.address
        reset_rc = 0
        try:
            self.dev.reset()
        except usb.core.USBError as error:
            if error.backend_error_code != -5:
                raise
            reset_rc = -5
        finally:
            usb.util.dispose_resources(self.dev)
            self.dev = None
        self.connect(wait=5)
        config, state = self.configuration(), self.state()
        require(config == 1 and (state.config, state.alternate, state.halted, state.ready,
                                 state.armed, state.injections) == (1, 0, 0, 1, 0, injections),
                f"after bus reset config={config}, {state}")
        self.claim_cdc()
        return f"libusb reset={reset_rc}, addr={old_address}->{self.dev.address}, {state}"


def run_trial(board, iteration, observed):
    config, baseline = board.configuration(), board.state()
    require((config, baseline.config, baseline.alternate, baseline.halted,
             baseline.ready, baseline.armed) == (1, 1, 0, 0, 1, 0),
            f"baseline config={config}, {baseline}")
    observed["F1"] = "PASS " + board.echo(iteration, 1)
    observed["current"] = "F2"
    failed = board.arm_and_stall(baseline.injections)
    observed["F2"] = f"PASS SET_CONFIGURATION STALL, {failed}"

    observed["current"] = "F3"
    config = board.configuration()
    require(config == failed.config, f"GET_CONFIGURATION={config}, {failed}")
    observed["F3"] = f"{'PASS' if config == 0 else 'FAIL'} GET_CONFIGURATION={config}"
    observed["F4"] = f"{'PASS' if failed.alternate == 0 else 'FAIL'} usbSetInterface={failed.alternate}"
    observed["F5"] = f"{'PASS' if failed.halted == 0 else 'FAIL'} isEndpointHalt={bool(failed.halted)}"
    observed["current"] = "F6"
    observed["F6"] = "PASS " + board.device_descriptor()
    observed["current"] = "F7"
    observed["F7"] = "PASS " + board.retry(failed.injections)
    observed["current"] = "F8"
    observed["F8"] = "PASS " + board.echo(iteration, 2)
    observed["current"] = "F9"
    failed_again = board.arm_and_stall(failed.injections)
    observed["F9"] = f"PASS second SET_CONFIGURATION STALL, {failed_again}; " + board.reset(failed_again.injections)
    observed["current"] = "F10"
    observed["F10"] = "PASS " + board.echo(iteration, 3)
    return "FAIL" if any(observed[step].startswith("FAIL") for step in STEPS) else "PASS"


def interrupted(_signum, _frame):
    raise KeyboardInterrupt


def positive(value):
    result = int(value)
    if result < 1:
        raise argparse.ArgumentTypeError("expected a positive integer")
    return result


def main():
    parser = argparse.ArgumentParser(description="T15 RA4M1 USB configuration failure recovery")
    parser.add_argument("--revision", required=True, help="TinyGo source revision of the flashed binary")
    parser.add_argument("--count", type=positive, default=1)
    parser.add_argument("--bus", type=positive)
    parser.add_argument("--ports", help="USB port chain on that bus, e.g. 1.2")
    parser.add_argument("--out", type=Path, default=Path(__file__).resolve().parents[1] / "results")
    args = parser.parse_args()
    if (args.bus is None) != (args.ports is None):
        parser.error("--bus and --ports must be supplied together")
    try:
        port = (args.bus, tuple(positive(i) for i in args.ports.split("."))) if args.ports else None
    except (ValueError, argparse.ArgumentTypeError):
        parser.error("--ports must be a dot-separated chain of positive integers")
    backend = usb.backend.libusb1.get_backend()
    if backend is None:
        parser.exit(1, "libusb 1.0 could not be loaded\n")
    signal.signal(signal.SIGTERM, interrupted)
    start, clock = timestamp(), time.monotonic()
    run_id = datetime.now().strftime("%Y%m%dT%H%M%S-%f")
    args.out.mkdir(parents=True, exist_ok=True)
    path = args.out / f"t15-{run_id}.csv"
    board = Board(backend, port)
    totals = Counter()
    run_error = ""
    print(f"T15 USB configuration failure recovery | {platform.platform()} | "
          f"revision={args.revision} | count={args.count}", flush=True)
    try:
        with path.open("x", newline="", encoding="utf-8") as file:
            writer = csv.writer(file)
            writer.writerow(("revision", "bus", "ports", "iteration", "start", "end",
                             "elapsed_s", "outcome", *STEPS))
            file.flush()
            board.connect()
            board.drivers = tuple(i for i in (0, 1) if board.dev.is_kernel_driver_active(i))
            board.claim_cdc()
            print(f"USB {VID:04x}:{PID:04x} bus={board.port[0]} ports={board.port[1]} "
                  f"address={board.dev.address}", flush=True)
            for iteration in range(1, args.count + 1):
                observed = {"current": "F1"}
                trial_start, trial_clock = timestamp(), time.monotonic()
                stop = False
                try:
                    verdict = run_trial(board, iteration, observed)
                except KeyboardInterrupt:
                    verdict, detail, stop = "ABORTED", "interrupted", True
                except (usb.core.USBTimeoutError, TimeoutError) as error:
                    verdict, detail, stop = "TIMEOUT", str(error), True
                except (usb.core.USBError, Failure) as error:
                    verdict, detail, stop = "FAIL", str(error), True
                if stop:
                    observed[observed["current"]] = f"{verdict} {detail}"
                elapsed = time.monotonic() - trial_clock
                totals[verdict] += 1
                writer.writerow((args.revision, board.port[0], ".".join(map(str, board.port[1])),
                                 iteration, trial_start, timestamp(), f"{elapsed:.3f}", verdict,
                                 *(observed.get(step, "SKIP") for step in STEPS)))
                file.flush()
                print(f"[{iteration}/{args.count}] {verdict} {elapsed:.3f}s "
                      f"(PASS={totals['PASS']} FAIL={totals['FAIL']} "
                      f"TIMEOUT={totals['TIMEOUT']} ABORTED={totals['ABORTED']})", flush=True)
                if verdict != "PASS":
                    for step in STEPS:
                        if observed.get(step, "").startswith(("FAIL", "TIMEOUT", "ABORTED")):
                            print(f"  {step} {observed[step]}", flush=True)
                if stop:
                    break
    except KeyboardInterrupt:
        run_error = "interrupted outside a trial"
    except (usb.core.USBError, Failure, OSError) as error:
        run_error = str(error)
    finally:
        try:
            board.close()
        except usb.core.USBError as error:
            run_error = f"{run_error} USB cleanup failed: {error}".strip()

    completed = totals["PASS"] + totals["FAIL"] + totals["TIMEOUT"]
    failures = totals["FAIL"] + totals["TIMEOUT"]
    rate = f"{failures / completed:.1%} ({failures}/{completed})" if completed else "n/a"
    passed = not run_error and totals["PASS"] == args.count
    if run_error:
        print(run_error, flush=True)
    aborted = totals["ABORTED"] or run_error == "interrupted outside a trial"
    result = "ABORTED" if aborted else "PASS" if passed else "FAIL"
    print(f"RESULT {result} | completed={completed}/{args.count} | "
          f"PASS={totals['PASS']} FAIL={totals['FAIL']} TIMEOUT={totals['TIMEOUT']} "
          f"ABORTED={totals['ABORTED']} | failure rate={rate}\n"
          f"{start} to {timestamp()} | {time.monotonic() - clock:.3f}s | CSV {path}", flush=True)
    return 130 if aborted else 0 if passed else 1


if __name__ == "__main__":
    raise SystemExit(main())
