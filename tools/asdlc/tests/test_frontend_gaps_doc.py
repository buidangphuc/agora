from __future__ import annotations

import re
from pathlib import Path

DOC = Path(__file__).resolve().parents[3] / "docs/frontend/gaps.md"


def _table() -> list[list[str]]:
    lines = [line for line in DOC.read_text().splitlines() if line.startswith("|")]
    return [[cell.strip() for cell in re.split(r"(?<!\\)\|", line)[1:-1]] for line in lines]


def test_closed_gaps_stay_closed():
    ids = {row[0] for row in _table()}
    assert "ID" in ids
    assert not ids & {"G9", "G10", "G11"}


def test_gaps_table_is_well_formed():
    header, divider, *rows = _table()
    assert header == ["ID", "Screen", "Need", "What is missing", "Template behaviour", "Owner"]
    assert set(divider) == {"---"}
    assert rows
    for row in rows:
        assert len(row) == len(header), row[0]
        assert all(row), row[0]
    ids = [row[0] for row in rows]
    assert [gap for gap in ids if not re.fullmatch(r"G\d+", gap)] == []
    assert len(ids) == len(set(ids))
