import json
import re

import pytest

from langfuse_setup import definitions as d
from langfuse_setup.settings import ROOT


@pytest.mark.parametrize("name", d.EVALUATOR_NAMES)
def test_prompt_is_guarded(name):
    prompt = d.load_prompt(name)
    assert "<input>\n{{input}}\n</input>" in prompt
    assert "<output>\n{{output}}\n</output>" in prompt
    assert d.GUARD_LINE in prompt
    assert "data" in prompt
    assert "between 0 and 1" in prompt
    assert "reason" in prompt
    assert set(re.findall(r"{{(\w+)}}", prompt)) == {"input", "output"}


def test_groundedness_has_no_context_rule():
    prompt = d.load_prompt("groundedness")
    assert "no context" in prompt
    assert "invented" in prompt


def test_evaluator_files_match_names():
    files = sorted(p.stem for p in (ROOT / "evaluators").glob("*.md"))
    assert files == sorted(d.EVALUATOR_NAMES)


def test_dataset_is_well_formed():
    rows = [
        json.loads(line) for line in (ROOT / "datasets" / "chat-mock.jsonl").read_text().splitlines() if line
    ]
    assert 10 <= len(rows) <= 15
    assert len({r["id"] for r in rows}) == len(rows)
    for row in rows:
        assert row["input"] and row["expected_output"] and "category" in row["metadata"]
