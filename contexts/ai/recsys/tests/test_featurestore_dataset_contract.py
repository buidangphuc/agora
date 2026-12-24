from __future__ import annotations

import hashlib
import json
from pathlib import Path

from recsys.config import Settings
from recsys.dataset import resolve_dataset
from recsys.interactions import dataset_triples
from recsys.pipeline import timestamped_interactions
from recsys.spark import build_spark

GOLDEN = Path(__file__).resolve().parents[2] / "featurestore/tests/golden/datasets/als_interactions/v3"


def test_resolves_the_featurestore_golden():
    dataset = resolve_dataset(Settings(dataset_dir=str(GOLDEN)))

    (manifest_file,) = GOLDEN.glob("*.manifest.json")
    manifest = json.loads(manifest_file.read_text())
    assert dataset.lineage == {
        "name": "als_interactions",
        "version": 3,
        "as_of": "2026-10-09T12:00:00Z",
        "sha256": manifest["file_sha256"],
    }
    assert hashlib.sha256(Path(dataset.path).read_bytes()).hexdigest() == manifest["file_sha256"]


def test_the_training_reads_every_row_of_the_featurestore_golden():
    settings = Settings(dataset_dir=str(GOLDEN), spark_master="local[1]")
    spark = build_spark(settings)
    try:
        events = spark.read.parquet(resolve_dataset(settings).path)
        triples = {(r["user_key"], r["listing_id"]): r["weight"] for r in dataset_triples(events).collect()}
        times = {
            (r["user_id"], r["listing_id"]): r["timestamp"]
            for r in timestamped_interactions(events).collect()
        }
    finally:
        spark.stop()

    assert triples == {("u1", "L1"): 5.0, ("u1", "L2"): 5.0, ("u2", "L1"): 10.0}
    latest = max(times.values())
    assert {pair: latest - at for pair, at in times.items()} == {
        ("u1", "L1"): 0.0,
        ("u1", "L2"): 3600.0,
        ("u2", "L1"): 7200.0,
    }
