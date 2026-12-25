import json
import random

import pytest

from datascience.components.data_transformation import DataTransformation
from datascience.constants import paths
from datascience.entity.config_entity import DataTransformationConfig

SEEDS = range(12)


@pytest.fixture()
def split(tmp_path, monkeypatch):
    for name in ("RAW_DATA", "TRAIN_FILE", "VAL_FILE", "TEST_FILE", "LABEL_MAP", "DATA_VERSION"):
        monkeypatch.setattr(paths, name, tmp_path / getattr(paths, name).name)

    def _split(rows, seed, group_field=None):
        paths.RAW_DATA.write_text("".join(json.dumps(row) + "\n" for row in rows))
        config = DataTransformationConfig("text", "label", 0.2, 0.2, seed, True, group_field)
        DataTransformation(config).transform()
        files = (paths.TRAIN_FILE, paths.VAL_FILE, paths.TEST_FILE)
        parts = [[json.loads(line) for line in file.read_text().splitlines()] for file in files]
        return parts, json.loads(paths.LABEL_MAP.read_text())

    return _split


def _rows(seed):
    rng = random.Random(seed)
    rows = [
        {"text": f"text {rng.randrange(150)}", "label": rng.choice("abc"), "seller": f"s{rng.randrange(40)}"}
        for _ in range(200)
    ]
    return [*rows, {"text": "the only one", "label": "rare", "seller": f"s{rng.randrange(40)}"}]


def _shared(parts, field):
    train, val, test = ({row[field] for row in part} for part in parts)
    return (train & val) | (train & test) | (val & test)


@pytest.mark.parametrize("group_field", [None, "seller"])
@pytest.mark.parametrize("seed", SEEDS)
def test_no_text_is_in_two_splits_and_none_is_lost(split, seed, group_field):
    rows = _rows(seed)
    parts, _ = split(rows, seed, group_field)
    assert all(parts)
    assert _shared(parts, "text") == set()
    assert {row["text"] for part in parts for row in part} == {row["text"] for row in rows}


@pytest.mark.parametrize("seed", SEEDS)
def test_no_group_is_in_two_splits(split, seed):
    parts, _ = split(_rows(seed), seed, "seller")
    assert _shared(parts, "seller") == set()


def test_the_label_map_knows_only_the_labels_of_the_train_split(split):
    held_out = 0
    for seed in SEEDS:
        (train, _, _), label_map = split(_rows(seed), seed)
        labels = sorted({row["label"] for row in train})
        assert label_map["label2id"] == {label: i for i, label in enumerate(labels)}
        assert label_map["id2label"] == {str(i): label for i, label in enumerate(labels)}
        held_out += "rare" not in labels
    assert held_out > 0


@pytest.mark.parametrize("group_field", [None, "seller"])
def test_a_seed_fixes_the_split(split, group_field):
    rows = _rows(1)
    first = split(rows, 1, group_field)
    assert split(rows, 1, group_field) == first
    assert split(rows, 2, group_field) != first
