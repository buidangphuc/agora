#!/usr/bin/env python3
"""Refuses a tracked file that names a real carrier."""
import re
import subprocess
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
NAMES = (
    "SPX",
    "GHN",
    "GHTK",
    "Viettel Post",
    "VNPost",
    "J&T",
    "Ninja Van",
    "Giao Hàng Nhanh",
    "Giao Hàng Tiết Kiệm",
)
ANY_CASE = ("SPX", "GHN", "GHTK", "Viettel Post", "VN Post", "J&T", "Ninja Van")
AS_WRITTEN = ("Giao Hàng Nhanh", "GIAO HÀNG NHANH", "Giao Hàng Tiết Kiệm", "GIAO HÀNG TIẾT KIỆM")


def spellings(names):
    return "|".join("[ _-]?".join(map(re.escape, name.split(" "))) for name in names)


NAME = re.compile(rf"(?<![^\W\d_])(?:(?i:{spellings(ANY_CASE)})|{spellings(AS_WRITTEN)})(?![^\W\d_])")
EXEMPT_DIRS = ("openspec/changes/archive/", "plans/")
EXEMPT_FILES = ("tools/asdlc/carrier_names.py", "tools/asdlc/tests/test_no_carrier_names.py")
LOCK_FILES = ("go.sum", "package-lock.json", "pnpm-lock.yaml", "yarn.lock", "uv.lock", "poetry.lock", "Cargo.lock")


def findings(path, text):
    return [
        f"{path}:{number}: {match.group()}"
        for number, line in enumerate(text.splitlines(), 1)
        for match in NAME.finditer(line)
    ]


def tracked_texts():
    listed = subprocess.run(["git", "-C", str(ROOT), "ls-files", "-z"], capture_output=True, check=True).stdout
    for path in filter(None, listed.decode().split("\0")):
        file = ROOT / path
        if path.startswith(EXEMPT_DIRS) or path in EXEMPT_FILES or file.name in LOCK_FILES:
            continue
        if file.is_symlink() or not file.is_file():
            continue
        data = file.read_bytes()
        if b"\0" in data:
            continue
        try:
            yield path, data.decode()
        except UnicodeDecodeError:
            continue


def tree_findings():
    return [line for path, text in tracked_texts() for line in findings(path, text)]


if __name__ == "__main__":
    found = tree_findings()
    sys.exit("a real carrier is named:\n" + "\n".join(found) if found else 0)
