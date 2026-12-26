import hashlib
import json
from pathlib import Path

import pyarrow.parquet as pq
from conftest import h, write_inputs
from test_materialize import ev, fact

from featurestore import cli

GOLDEN = Path(__file__).parent / "golden" / "datasets" / "als_interactions" / "v4"
RANK_GOLDEN = Path(__file__).parent / "golden" / "datasets" / "rank_training" / "v2"
STEM = "as_of=20261009T120000Z"


def _build(dirs, env):
    write_inputs(
        dirs[0],
        [
            ev("e1", "add_to_cart", "u1", "L1", h(1)),
            ev("e2", "view", "u1", "L2", h(3)),
            ev("e3", "view", "u1", "L2", h(4)),
            ev("e4", "purchase", "u2", "L1", h(3)),
            ev("e5", "add_to_cart", "erased:u9", "L1", h(1)),
        ],
        [fact("f1", "favorite_added", "u1", h(2), listing="L2")],
    )
    assert cli.main(["dataset"], env=env) == 0
    return dirs[1] / "datasets" / "als_interactions" / "v4"


def _read(directory):
    table = pq.read_table(directory / f"{STEM}.parquet")
    rows = sorted(table.to_pylist(), key=lambda r: (r["user_key"], r["listing_id"]))
    manifest = json.loads((directory / f"{STEM}.manifest.json").read_text())
    return table.schema, rows, manifest


def test_the_built_dataset_equals_the_golden_that_recsys_reads(dirs, env):
    schema, rows, manifest = _read(_build(dirs, env))
    golden_schema, golden_rows, golden_manifest = _read(GOLDEN)

    assert schema.equals(golden_schema)
    assert rows == golden_rows
    assert len(rows) == 3
    for directory, found in ((dirs[1] / "datasets/als_interactions/v4", manifest), (GOLDEN, golden_manifest)):
        content = (directory / f"{STEM}.parquet").read_bytes()
        assert found["file_sha256"] == hashlib.sha256(content).hexdigest()
    assert {**manifest, "file_sha256": ""} == {**golden_manifest, "file_sha256": ""}


def test_the_built_ranking_dataset_equals_the_golden_that_recsys_reads(dirs, env):
    write_inputs(
        dirs[0],
        [
            ev("i1", "impression", "u1", "L1", h(5), impression="I1", position=1),
            ev("i2", "impression", "u1", "L2", h(5), impression="I1", position=2),
            ev("i3", "impression", "u1", "L3", h(5), impression="I1", position=3),
            ev("c1", "click", "u1", "L1", h(4), impression="I1"),
            ev("a2", "add_to_cart", "u1", "L2", h(4), impression="I1"),
        ],
    )
    assert cli.main(["dataset"], env=env) == 0
    schema, rows, manifest = _read(dirs[1] / "datasets" / "rank_training" / "v2")
    golden_schema, golden_rows, golden_manifest = _read(RANK_GOLDEN)

    assert schema.equals(golden_schema)
    assert rows == golden_rows
    assert [(r["listing_id"], r["position"], r["label"]) for r in rows] == [
        ("L1", 1, 1),
        ("L2", 2, 2),
        ("L3", 3, 0),
    ]
    content = (RANK_GOLDEN / f"{STEM}.parquet").read_bytes()
    assert golden_manifest["file_sha256"] == hashlib.sha256(content).hexdigest()
    assert {**manifest, "file_sha256": ""} == {**golden_manifest, "file_sha256": ""}
