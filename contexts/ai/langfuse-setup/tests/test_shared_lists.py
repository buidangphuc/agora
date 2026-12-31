import json
from pathlib import Path

from langfuse_setup import assistant_experiment, definitions

SHARED = Path(__file__).parents[4] / "contracts" / "testdata"


def _shared(name: str) -> list[str]:
    return json.loads((SHARED / name).read_text(encoding="utf-8"))


def test_the_features_and_judges_are_the_shared_lists() -> None:
    assert list(assistant_experiment.FEATURES) == _shared("assistant-features.json")
    assert list(definitions.EVALUATOR_NAMES) == _shared("judge-criteria.json")
