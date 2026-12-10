import json
from pathlib import Path

from langfuse_setup import definitions as d

FIXTURE = json.loads((Path(__file__).parent / "fixtures" / "evaluator_categorical_4_88_0.json").read_text())


def test_bootstrap_creates_judges_output_definition_matches_recorded_shape():
    recorded = FIXTURE["create_request"]["body"]["outputDefinition"]
    for name in d.EVALUATOR_NAMES:
        out = d.evaluator_definition(name)["outputDefinition"]
        assert out["dataType"] == recorded["dataType"]
        assert out["categories"] == recorded["categories"]
        assert set(out) == set(recorded)
        assert out["scoreReasoningInstructions"]


def test_bootstrap_creates_judges_has_no_numeric_bounds():
    for name in d.EVALUATOR_NAMES:
        out = d.evaluator_definition(name)["outputDefinition"]
        assert "minValue" not in out and "maxValue" not in out


def test_evaluator_patch_body_keys_match_recorded_fixture():
    comparable = d.evaluator_comparable(d.evaluator_definition("relevance"))
    assert set(comparable) == set(FIXTURE["patch_request"]["body_keys"])
