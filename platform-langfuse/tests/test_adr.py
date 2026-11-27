import re
from pathlib import Path

from langfuse_setup.adr_check import check_adr, missing_statements

ADR = (
    Path(__file__).resolve().parents[2]
    / "platform-core"
    / "docs"
    / "ADR"
    / "0019-langfuse-llm-observability.md"
)


def test_adr_records_split_exception_privacy():
    assert ADR.is_file()
    assert check_adr(ADR) == []


def test_missing_privacy_rule_fails(tmp_path):
    text = ADR.read_text(encoding="utf-8")
    stripped = re.sub(
        r"[^.\n]*must not receive raw person identifiers[^.\n]*\.", "", text, flags=re.IGNORECASE
    )
    assert stripped != text
    copy = tmp_path / ADR.name
    copy.write_text(stripped, encoding="utf-8")
    missing = check_adr(copy)
    assert missing == ["no-raw-identifier rule"]
    assert "no-raw-identifier rule" in missing_statements(stripped)
