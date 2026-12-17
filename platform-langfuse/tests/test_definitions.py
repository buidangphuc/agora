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


def test_experiment_traces_carry_tags_matched_by_rule_filter_bootstrap_creates_judges(settings, monkeypatch):
    from contextlib import contextmanager

    from langfuse_setup import experiment
    from tests.conftest import FakeLangfuse
    from tests.test_experiment import FakeDataset, FakeGateway, FakeSdk

    seen = []

    @contextmanager
    def capture(**kwargs):
        if "tags" in kwargs:
            seen.append(list(kwargs["tags"]))
        yield

    monkeypatch.setattr(experiment, "propagate_attributes", capture)
    fake = FakeLangfuse()
    sdk = FakeSdk(FakeDataset(fake))
    experiment.run_experiment(fake.api(settings), sdk, FakeGateway().client(), "tagrun", sleep=lambda s: None)
    rule_tags = next(f["value"] for f in d.rule_filter() if f["column"] == "tags")
    assert seen
    assert all(set(tags) & set(rule_tags) for tags in seen)


def test_language_tone_judges_the_shopper_language():
    prompt = d.load_prompt("language_tone")
    lowered = prompt.lower()
    assert "language of the question" in lowered
    assert "unclear" in lowered
    assert "fall back to vietnamese" in lowered
    assert "polite" in lowered
    assert "concise" in lowered
    assert "pass if the answer is fluent, polite and well-formed vietnamese" not in lowered
    assert "pass if the answer is fluent, polite and well-formed in the shopper's language" in lowered


def test_groundedness_reads_the_card_facts_in_the_output():
    prompt = d.load_prompt("groundedness")
    lowered = prompt.lower()
    assert "`cards`" in prompt
    assert "listing facts" in lowered
    assert "no context" in lowered
    assert "invented" in lowered
