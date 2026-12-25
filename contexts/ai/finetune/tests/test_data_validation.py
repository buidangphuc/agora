"""The data gate before the split: which rows stop the pipeline."""

import json

import pytest

from datascience.components.data_validation import DataValidation
from datascience.constants import paths
from datascience.entity.config_entity import DataValidationConfig
from datascience.pipeline import stages

GOOD = {"text": "stocks rally", "label": "Business"}


@pytest.fixture()
def validate(tmp_path, monkeypatch):
    monkeypatch.setattr(paths, "RAW_DATA", tmp_path / "data.jsonl")
    monkeypatch.setattr(paths, "STATUS_FILE", tmp_path / "status.txt")
    monkeypatch.setattr(paths, "ensure_dirs", lambda: None)

    def _validate(rows):
        paths.RAW_DATA.write_text("".join(json.dumps(r) + "\n" for r in rows), encoding="utf-8")
        return DataValidation(DataValidationConfig(text_field="text", label_field="label")).validate()

    return _validate


@pytest.mark.parametrize(
    ("row", "valid"),
    [
        pytest.param(GOOD, True, id="good"),
        pytest.param({**GOOD, "label": 0}, True, id="class zero is a label"),
        pytest.param({"text": "stocks rally"}, False, id="no label field"),
        pytest.param({"label": "Business"}, False, id="no text field"),
        pytest.param({**GOOD, "text": ""}, False, id="empty text"),
        pytest.param({**GOOD, "text": "   "}, False, id="blank text"),
        pytest.param({**GOOD, "text": None}, False, id="null text"),
        pytest.param({**GOOD, "label": None}, False, id="null label"),
        pytest.param({**GOOD, "label": ""}, False, id="empty label"),
    ],
)
def test_one_bad_row_refuses_the_file(validate, row, valid):
    assert validate([GOOD] * 99 + [row]) is valid
    assert paths.STATUS_FILE.read_text() == f"Validation status: {valid}"


def test_the_stage_stops_on_a_refused_file(validate):
    validate([GOOD])
    stages.run_validate()

    validate([{**GOOD, "label": None}])
    with pytest.raises(ValueError, match="data validation failed"):
        stages.run_validate()
