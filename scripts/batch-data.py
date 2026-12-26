#!/usr/bin/env python3
"""Portable manifest checks and conservative verdict reading for run-mcu-common.sh."""

import hashlib
import json
import pathlib
import re
import sys


def digest(path):
    value = hashlib.sha256()
    with path.open("rb") as stream:
        for chunk in iter(lambda: stream.read(1024 * 1024), b""):
            value.update(chunk)
    return value.hexdigest()


def artifact(directory, case, target, scheduler):
    ext = "bin" if target == "arduino-uno-r4-wifi" else "uf2"
    if case == "t16":
        found = []
        for parent in (directory, directory / "t16", directory / "t16-manual"):
            for manifest in parent.glob(f"t16-{target}-{scheduler}-*.json"):
                meta = json.loads(manifest.read_text(encoding="utf-8"))
                binary = manifest.with_suffix("." + ext)
                if (meta.get("Test"), meta.get("Target"), meta.get("Scheduler")) != ("T16", target, scheduler):
                    continue
                build_id = meta.get("BuildID", "")
                if not re.fullmatch(r"[0-9a-f]{56}", build_id) or not manifest.stem.endswith("-" + build_id):
                    continue
                if not binary.is_file() or digest(binary) != meta.get("FirmwareSHA256", "").lower():
                    raise ValueError(f"T16 firmware hash mismatch: {manifest}")
                found.append((binary, manifest))
        if len(found) != 1:
            raise ValueError(f"expected exactly one T16 BuildID manifest for {target}/{scheduler}; got {len(found)}")
        return *found[0], digest(found[0][0])
    binary = directory / f"{case}-{target}-{scheduler}.{ext}"
    rows = json.loads((directory / "results.json").read_text(encoding="utf-8"))
    matching = [r for r in rows if (r.get("case"), r.get("target"), r.get("scheduler")) == (case, target, scheduler)]
    if len(matching) != 1 or not binary.is_file():
        raise ValueError(f"missing/ambiguous artifact: {case}/{target}/{scheduler}")
    actual = digest(binary)
    if actual != matching[0].get("sha256", "").lower():
        raise ValueError(f"firmware hash mismatch: {binary}")
    return binary, pathlib.Path("-"), actual


def verdict(path, rc, case):
    text = path.read_text(encoding="utf-8", errors="replace")
    if rc == 130:
        return "ABORTED"
    if rc == 124:
        return "TIMEOUT"
    if case == "t0":
        if re.search(r"(?m)^\s*FAIL:\s*[1-9]", text):
            return "FAIL"
        if re.search(r"(?m)^\s*TIMEOUT:\s*[1-9]", text):
            return "TIMEOUT"
        if rc != 0 or re.search(r"(?m)^Test Result: (?:ERROR|ABORTED)$", text):
            return "ERROR"
        return "VISUAL" if re.search(r"(?m)^Test Result: DONE$", text) else "ERROR"
    patterns = (
        r"(?m)^RESULT:\s*(PASS|FAIL|ERROR|TIMEOUT|ABORTED|NOT_TESTED)\b",
        r"(?m)^RESULT\s+(PASS|FAIL|ERROR|TIMEOUT|ABORTED|NOT_TESTED)\b",
        r"(?m)^Result\s*:\s*(PASS|FAIL|ERROR|TIMEOUT|ABORTED|NOT_TESTED)\b",
        r"(?m)^Result:\s*(COMPLETED|PASSED|FAILED|SKIPPED|INTERRUPTED|ABORTED)\b",
    )
    matches = [(m.start(), m.group(1)) for p in patterns for m in re.finditer(p, text)]
    if not matches:
        return "ERROR"
    status = max(matches)[1]
    status = {"COMPLETED": "PASS", "PASSED": "PASS", "FAILED": "FAIL", "SKIPPED": "SKIP", "INTERRUPTED": "ABORTED"}.get(status, status)
    if status == "FAIL":
        if re.search(r"(?m)^\s*FAIL(?:=|:)\s*[1-9]", text):
            pass
        elif re.search(r"(?m)^\s*TIMEOUT(?:=|:)\s*[1-9]", text):
            status = "TIMEOUT"
    if rc != 0 and status == "PASS":
        return "ERROR"
    return status


def main():
    try:
        if sys.argv[1] == "artifact":
            binary, manifest, sha = artifact(pathlib.Path(sys.argv[2]), *sys.argv[3:6])
            print(f"{binary}\t{manifest}\t{sha}")
        elif sys.argv[1] == "verdict":
            print(verdict(pathlib.Path(sys.argv[2]), int(sys.argv[3]), sys.argv[4]))
        else:
            raise ValueError("unknown command")
    except (OSError, ValueError, KeyError, json.JSONDecodeError) as error:
        print(error, file=sys.stderr)
        return 2
    return 0


if __name__ == "__main__":
    sys.exit(main())
