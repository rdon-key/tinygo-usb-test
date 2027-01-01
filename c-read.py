import os
import select
import sys
import time

device = sys.argv[1]
fd = os.open(device, os.O_RDONLY | os.O_NONBLOCK)
deadline = time.monotonic() + 15
count = 0

print("Press the BOOTSEL button once.", flush=True)

try:
    while time.monotonic() < deadline:
        remaining = deadline - time.monotonic()
        ready, _, _ = select.select([fd], [], [], max(0, remaining))
        if not ready:
            break

        data = os.read(fd, 64)
        if not data:
            break

        count += 1
        print(
            f"Report {count}: length={len(data)} "
            f"data={data.hex(' ').upper()}",
            flush=True,
        )
finally:
    os.close(fd)

print(f"Total reports: {count}")
