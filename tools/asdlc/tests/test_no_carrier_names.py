import sys
from pathlib import Path

import pytest

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))

from carrier_names import NAMES, findings, tree_findings


def test_no_tracked_file_names_a_real_carrier():
    found = tree_findings()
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
