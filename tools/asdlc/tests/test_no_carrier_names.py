import re
import subprocess
from pathlib import Path

import pytest

ROOT = Path(__file__).resolve().parents[3]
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
NAME = re.compile(r"(?<![^\W\d_])(?:" + "|".join(map(re.escape, NAMES)) + r")(?![^\W\d_])")
EXEMPT_DIRS = ("openspec/changes/archive/", "plans/")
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
        if path.startswith(EXEMPT_DIRS) or file.name in LOCK_FILES or file == Path(__file__).resolve():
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


def test_no_tracked_file_names_a_real_carrier():
    found = [line for path, text in tracked_texts() for line in findings(path, text)]
    assert not found, "a real carrier is named:\n" + "\n".join(found)


@pytest.mark.parametrize("name", NAMES)
def test_each_name_is_found_with_its_line(name):
    assert findings("a.txt", f"first\nsent by {name} today") == [f"a.txt:2: {name}"]


@pytest.mark.parametrize("sample", ["SPX_STANDARD", "SPX_VN_", "SPX123456", '"GHN-1"'])
def test_a_name_beside_a_digit_or_a_sign_is_found(sample):
    assert findings("a.txt", sample)


@pytest.mark.parametrize("sample", [
    "VNPOST", "VnPost", "vnpost", "VIETTEL POST", "ViettelPost", "VIETTEL_POST", "viettel-post", "NINJA VAN", "NinjaVan",
    "ghn", "Ghtk", "spx_standard", "j&t", "GIAO HÀNG NHANH", "GiaoHàngNhanh", "GIAO HÀNG TIẾT KIỆM",
])
def test_other_spellings_of_a_name_are_found(sample):
    assert findings("a.txt", sample)


@pytest.mark.parametrize("sample", ["Giao hàng nhanh trong ngày", "GHNX", "aSPX", "Đơn GHNđ"])
def test_ordinary_words_pass(sample):
    assert findings("a.txt", sample) == []
