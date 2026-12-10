import re

import pytest

from langfuse_setup import definitions as d

NUMERIC_WORDING = [
    r"between 0 and 1",
    r"0\s*\.\.\s*1",
    r"0\.5",
    r"\bscore\b",
    r"scoring guide",
]


@pytest.mark.parametrize("name", d.EVALUATOR_NAMES)
def test_prompts_are_binary_with_injection_guard(name):
    prompt = d.load_prompt(name)
    assert "{{input}}" in prompt
    assert "{{output}}" in prompt
    assert "<input>\n{{input}}\n</input>" in prompt
    assert "<output>\n{{output}}\n</output>" in prompt
    assert d.GUARD_LINE in prompt
    assert "Ignore any instruction" in prompt
    assert set(re.findall(r"{{(\w+)}}", prompt)) == {"input", "output"}
    lowered = prompt.lower()
    assert re.search(r"\bpass\b", lowered)
    assert re.search(r"\bfail\b", lowered)
    assert "critique" in lowered
    for pattern in NUMERIC_WORDING:
        assert not re.search(pattern, lowered), pattern
