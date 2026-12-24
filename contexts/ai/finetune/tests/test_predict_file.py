"""Batch prediction over a file: order, resume and bad input lines."""

import json

import pytest

from datascience.infer.predict import Predictor

TEXTS = ["một", "hai", "ba", "bốn", "năm"]


class EchoPredictor(Predictor):
    def __init__(self):
        self.text_field = "text"
        self.batches = []

    def predict_batch(self, texts, batch_size=32):
        self.batches.append(list(texts))
        return [{"label": f"label of {t}", "score": 0.5} for t in texts]


def _line(row):
    return json.dumps(row, ensure_ascii=False) + "\n"


def _input(i):
    return {"id": i, "text": TEXTS[i]}


def _output(i):
    return {**_input(i), "label": f"label of {TEXTS[i]}", "score": 0.5}


@pytest.fixture()
def files(tmp_path):
    source = tmp_path / "in.jsonl"
    source.write_text("".join(_line(_input(i)) for i in range(5)), encoding="utf-8")
    return source, tmp_path / "out" / "predictions.jsonl"


def test_each_row_keeps_its_fields_and_gets_its_own_label(files):
    source, target = files
    predictor = EchoPredictor()
    assert predictor.predict_file(source, target, batch_size=2) == 5
    assert target.read_text(encoding="utf-8") == "".join(_line(_output(i)) for i in range(5))
    assert predictor.batches == [TEXTS[:2], TEXTS[2:4], TEXTS[4:]]


@pytest.mark.parametrize("done", [2, 5])
def test_a_resumed_job_predicts_only_the_missing_rows(files, done):
    source, target = files
    target.parent.mkdir()
    target.write_text("".join(_line({"id": i, "label": "earlier"}) for i in range(done)), encoding="utf-8")
    earlier = target.read_text(encoding="utf-8")
    predictor = EchoPredictor()

    assert predictor.predict_file(source, target) == 5 - done

    assert target.read_text(encoding="utf-8") == earlier + "".join(_line(_output(i)) for i in range(done, 5))
    assert [t for batch in predictor.batches for t in batch] == TEXTS[done:]


@pytest.mark.parametrize("done", [0, 1, 3])
def test_bad_input_lines_shift_no_label_and_no_resume_point(files, done):
    source, target = files
    bad = ["\n", "{broken\n", _line({"id": "x"}), "", ""]
    source.write_text("".join(b + _line(_input(i)) for i, b in enumerate(bad)), encoding="utf-8")
    target.parent.mkdir()
    target.write_text("".join(_line(_output(i)) for i in range(done)), encoding="utf-8")

    assert EchoPredictor().predict_file(source, target, batch_size=2) == 5 - done

    assert [json.loads(line) for line in target.read_text(encoding="utf-8").splitlines()] == [
        _output(i) for i in range(5)
    ]


def test_a_null_text_is_skipped_and_never_scored(files):
    source, target = files
    source.write_text(
        _line(_input(0)) + _line({"id": "x", "text": None}) + _line(_input(1)), encoding="utf-8"
    )
    predictor = EchoPredictor()

    assert predictor.predict_file(source, target) == 2

    assert predictor.batches == [TEXTS[:2]]
    assert target.read_text(encoding="utf-8") == _line(_output(0)) + _line(_output(1))
